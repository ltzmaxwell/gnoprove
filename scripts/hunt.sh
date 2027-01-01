#!/bin/sh
# Differential wrong-proof hunter (Phase 1):
# For every function gnoprove reports verified under <roots>, restate its
# contract as a Gno VM test via -oracle -fuzz and run it under `gno test`.
# Any contract the real Gno VM breaks is a wrong proof.
#
# Usage:
#   sh scripts/hunt.sh [options] <root> [<root>...]
#
# Options:
#   -bin <path>            gnoprove binary under test (default: build HEAD into tmp)
#   -oracle-bin <path>     gnoprove binary for -oracle generation (default: build HEAD)
#   -gno <path>            gno CLI binary (default: $GNOBIN or built from $GNOROOT)
#   -fuzz <N>              random sample tuples per contract (default: 20)
#   -seed <S>              PRNG seed for -oracle -fuzz (default: UTC YYYYMMDD)
#   -mutate                run -mutate on verified functions (report only, never fails)
#   -mutate-report <file>  write surviving mutants with their promises here (implies -mutate)
#   -mutate-limit <N>      cap mutants tested per verified file (default: 0 = all)
#   -out <dir>             save per-hit repro logs, mutations.txt, and summary.txt here
#
# Output: one tab-separated HIT line on stdout per broken promise; exits 1 on
# any hit, 0 when zero hits are found. Surviving mutants are reported, not
# failures. One prover (Docker) runs at a time.
set -eu

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
GNO="${GNO:-${GNOROOT:-$REPO_ROOT/../gno}}"
GNO="$(cd "$GNO" && pwd)" || { echo "hunt.sh: cannot find GNOROOT ($GNO)" >&2; exit 2; }
export GNOROOT="$GNO"

BIN="${GNOPROVE_BIN:-}"
ORACLE_BIN=""
GNOBIN="${GNOBIN:-}"
FUZZ="${HUNT_FUZZ:-20}"
SEED="${HUNT_SEED:-$(date -u +%Y%m%d)}"
OUT_DIR=""
DO_MUTATE=0
MUTATE_REPORT=""
MUTATE_LIMIT="${HUNT_MUTATE_LIMIT:-0}"

while [ $# -gt 0 ]; do
	case "$1" in
	-bin) BIN="$2"; shift 2 ;;
	-bin=*) BIN="${1#-bin=}"; shift ;;
	-oracle-bin) ORACLE_BIN="$2"; shift 2 ;;
	-oracle-bin=*) ORACLE_BIN="${1#-oracle-bin=}"; shift ;;
	-gno) GNOBIN="$2"; shift 2 ;;
	-gno=*) GNOBIN="${1#-gno=}"; shift ;;
	-fuzz) FUZZ="$2"; shift 2 ;;
	-fuzz=*) FUZZ="${1#-fuzz=}"; shift ;;
	-seed) SEED="$2"; shift 2 ;;
	-seed=*) SEED="${1#-seed=}"; shift ;;
	-mutate) DO_MUTATE=1; shift ;;
	-mutate-report) DO_MUTATE=1; MUTATE_REPORT="$2"; shift 2 ;;
	-mutate-report=*) DO_MUTATE=1; MUTATE_REPORT="${1#-mutate-report=}"; shift ;;
	-mutate-limit) MUTATE_LIMIT="$2"; shift 2 ;;
	-mutate-limit=*) MUTATE_LIMIT="${1#-mutate-limit=}"; shift ;;
	-out) OUT_DIR="$2"; shift 2 ;;
	-out=*) OUT_DIR="${1#-out=}"; shift ;;
	-h|--help)
		sed -n '2,22p' "$0"
		exit 0
		;;
	--) shift; break ;;
	-*) echo "hunt.sh: unknown option: $1" >&2; exit 2 ;;
	*) break ;;
	esac
done

if [ $# -eq 0 ]; then
	echo "usage: sh scripts/hunt.sh [options] <root> [<root>...]" >&2
	exit 2
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

if [ -z "$BIN" ]; then
	BIN="$TMP/gnoprove-under-test"
	(cd "$REPO_ROOT" && go build -o "$BIN" .)
fi
if [ -z "$ORACLE_BIN" ]; then
	ORACLE_BIN="$TMP/gnoprove-oracle"
	(cd "$REPO_ROOT" && go build -o "$ORACLE_BIN" .)
fi
if [ -z "$GNOBIN" ] || [ ! -x "$GNOBIN" ]; then
	GNOBIN="$TMP/gno"
	go build -C "$GNO" -o "$GNOBIN" ./gnovm/cmd/gno
fi

Z3FLAG=""
Z3DIR="${Z3:-${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin}"
if [ -x "$Z3DIR/z3" ]; then
	Z3FLAG="-z3 $Z3DIR"
fi

if [ -n "$OUT_DIR" ]; then
	mkdir -p "$OUT_DIR"
	if [ "$DO_MUTATE" -eq 1 ] && [ -z "$MUTATE_REPORT" ]; then
		MUTATE_REPORT="$OUT_DIR/mutations.txt"
	fi
fi
MUTATE_TMP="$TMP/mutations.txt"
: > "$MUTATE_TMP"
MUT_EVAL=0
MUT_KILLED=0
MUT_SURVIVED=0

# Offline GNOHOME cache populated from pinned $GNOROOT/examples (no network).
HOME_="$TMP/gnohome"
mkdir -p "$HOME_/pkg/mod"
python3 -I - "$GNO/examples" "$HOME_/pkg/mod" <<'PY'
import hashlib, os, shutil, sys
src, mod = sys.argv[1], sys.argv[2]
CH = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"
def bech32(data):
    acc = bits = 0; out = []
    for b in data:
        acc = (acc << 8) | b; bits += 8
        while bits >= 5: bits -= 5; out.append((acc >> bits) & 31)
    if bits: out.append((acc << (5 - bits)) & 31)
    c = 1
    for x in [3, 0, 7] + out + [0] * 6:
        top = c >> 25; c = (c & 0x1ffffff) << 5 ^ x
        for i, g in enumerate([0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3]):
            c ^= g if (top >> i) & 1 else 0
    c ^= 1
    return "g1" + "".join(CH[d] for d in out + [(c >> 5 * (5 - i)) & 31 for i in range(6)])
os.makedirs(os.path.join(mod, ".markers"), exist_ok=True)
gno_land = os.path.join(src, "gno.land")
if os.path.isdir(gno_land):
    for d, _, files in os.walk(gno_land):
        if "gnomod.toml" not in files:
            continue
        pkg = os.path.relpath(d, src)
        to = os.path.join(mod, pkg)
        os.makedirs(to, exist_ok=True)
        for sub in (d, os.path.join(d, "filetests")):
            for f in (os.listdir(sub) if os.path.isdir(sub) else []):
                p = os.path.join(sub, f)
                if os.path.isfile(p):
                    shutil.copy(p, to)
        addr = bech32(hashlib.sha256(("pkgPath:" + pkg).encode()).digest()[:20])
        open(os.path.join(mod, ".markers", addr), "w").close()
PY

wait_prover_idle() {
	if command -v docker >/dev/null 2>&1; then
		while [ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' 2>/dev/null | grep -v '^gnoprove-warm-' | grep -c . || true)" != "0" ]; do
			sleep 2
		done
	fi
}

packageName() {
	[ -f "$1" ] || return 0
	sed -n 's/^package[[:space:]][[:space:]]*\([A-Za-z0-9_]*\).*/\1/p' "$1" | head -1
}

usesRealm() {
	grep -qE '^[[:space:]]*var[[:space:](]' "$1" && return 0
	grep -qE '"gno\.land/r/' "$1" && return 0
	grep -qE '(^|[^A-Za-z0-9_])(cross|realm)[[:space:]]*\(' "$1" && return 0
	return 1
}

importsOf() {
	awk '
	/^[[:space:]]*import[[:space:]]*\(/ { inb = 1; next }
	inb && /^[[:space:]]*\)/ { inb = 0; next }
	inb && match($0, /"[^"]+"/) { print substr($0, RSTART + 1, RLENGTH - 2); next }
	/^[[:space:]]*import[[:space:]]+"/ { match($0, /"[^"]+"/); if (RLENGTH) print substr($0, RSTART + 1, RLENGTH - 2) }
	' "$1"
}

# contractLabels lists every function/method in file (including unexported) that
# carries a // @ contract block above it.
contractLabels() {
	awk '
	/^[[:space:]]*\/\/ @/ { has = 1; next }
	/^[[:space:]]*func[[:space:]]+/ {
		if (has) {
			s = $0; sub(/^[[:space:]]*func[[:space:]]+/, "", s)
			if (substr(s, 1, 1) == "(") {
				r = s; sub(/^\(/, "", r); sub(/\).*/, "", r)
				n = r; sub(/^.*[[:space:]]/, "", n); sub(/^\*/, "", n)
				m = s; sub(/^\([^)]*\)[[:space:]]*/, "", m); sub(/[[:space:](].*/, "", m)
				print n "." m
			} else {
				n = s; sub(/[[:space:](].*/, "", n)
				print n
			}
		}
		has = 0; next
	}
	/^[[:space:]]*$/ { next }
	{ has = 0 }
	' "$1" | sort -u | tr '\n' ',' | sed 's/,$//'
}

fixShortPkg() {
	for g in "$1"/pkg/*.gno; do
		[ -f "$g" ] || continue
		old="$(packageName "$g")"
		[ -n "$old" ] || continue
		printf '%s' "$old" | grep -qE '^[a-z][a-z0-9_]+$' && continue
		OLDPKG="$old" NEWPKG="${old}x" perl -pi -e 's/^package \Q$ENV{OLDPKG}\E\s*$/package $ENV{NEWPKG}/' "$g" 2>/dev/null || :
	done
}

rewriteImport() {
	OLD="$1" NEW="$2" ALIAS="$3"
	export OLD NEW ALIAS
	find "$4" -name '*.gno' -exec perl -pi -e '
		s/\bimport(\s+)"\Q$ENV{OLD}\E"/import$1$ENV{ALIAS} "$ENV{NEW}"/g;
		s/(\b[A-Za-z_][A-Za-z0-9_]*\s+)"\Q$ENV{OLD}\E"/$1"$ENV{NEW}"/g;
		s{"\Q$ENV{OLD}\E"}{$ENV{ALIAS} "$ENV{NEW}"}g;
	' {} + 2>/dev/null || :
}

resolveDeps() {
	work="$1"
	src="$2"
	changed=1
	while [ "$changed" = 1 ]; do
		changed=0
		for g in "$work"/pkg/*.gno "$work"/deps/*/*.gno; do
			[ -f "$g" ] || continue
			for ip in $(importsOf "$g"); do
				case "$ip" in
				*/*) : ;;
				*) continue ;;
				esac
				[ -d "$GNO/gnovm/stdlibs/$ip" ] && continue
				case "$ip" in gno.land/p/gnoprove/deps/*) continue ;; esac
				fix=""
				for root in "$REPO_ROOT/testdata/p" "$(dirname "$src")/p"; do
					if [ -d "$root/$ip" ]; then fix="$root/$ip"; break; fi
				done
				if [ -n "$fix" ]; then
					slug="$(printf '%s' "$ip" | tr '/.' '__')"
					new="gno.land/p/gnoprove/deps/$slug"
					mkdir -p "$work/deps/$slug"
					cp "$fix"/*.gno "$work/deps/$slug/" 2>/dev/null || :
					rm -f "$work/deps/$slug"/*_test.gno
					find "$work/deps/$slug" -name '*.gno' -exec perl -pi -e 's/^type (\w+) = (\*.*)$/type $1 $2/' {} + 2>/dev/null || :
					first="$(ls "$work/deps/$slug"/*.gno 2>/dev/null | head -1)"
					[ -n "$first" ] || return 1
					oldpkg="$(packageName "$first")"
					if ! printf '%s' "$oldpkg" | grep -qE '^[a-z][a-z0-9_]+$'; then
						OLDPKG="$oldpkg" NEWPKG="${oldpkg}x" find "$work/deps/$slug" -name '*.gno' -exec perl -pi -e 's/^package \Q$ENV{OLDPKG}\E\s*$/package $ENV{NEWPKG}/' {} + 2>/dev/null || :
					fi
					printf 'module = "%s"\n\ngno = "0.9"\n' "$new" > "$work/deps/$slug/gnomod.toml"
					rewriteImport "$ip" "$new" "$oldpkg" "$work"
					changed=1
				elif [ "${ip#gno.land/}" != "$ip" ]; then
					: # resolved via offline GNOHOME
				else
					return 1
				fi
			done
		done
	done
	return 0
}

isRawPremise() {
	printf '%s\n' "$1" | grep -qE '^PREMISES .*\(((raw )?(assume|inhale)|raw (assignment|goto|bodiless|axiom|domain|call))'
}

FILES_LIST="$TMP/files.txt"
CASES_LIST="$TMP/cases.txt"
: > "$FILES_LIST"
: > "$CASES_LIST"
for root in "$@"; do
	if [ -f "$root" ]; then
		case "$root" in
		*/hunt.case|hunt.case) printf '%s\n' "$root" >> "$CASES_LIST" ;;
		*) printf '%s\n' "$root" >> "$FILES_LIST" ;;
		esac
	elif [ -d "$root" ]; then
		find "$root" -type f -name 'hunt.case' | sort >> "$CASES_LIST"
		find "$root" -type f -name '*.gno' | sort | while IFS= read -r f; do
			case "$f" in
			*_test.gno|*_oracle_test.gno|*.spec.gno) continue ;;
			*/testdata/p/*|testdata/p/*|*/filetests/*|filetests/*|*/.git/*|*/.worktrees/*) continue ;;
			*/testdata/opq/p/*|testdata/opq/p/*) continue ;;
			esac
			[ -f "$(dirname "$f")/hunt.case" ] && continue
			printf '%s\n' "$f" >> "$FILES_LIST"
		done
	else
		echo "hunt.sh: path not found: $root" >&2
		exit 2
	fi
done

# HUNT_SHARD=i/n takes every n-th file with a contract, starting at i (from 0).
if [ -n "${HUNT_SHARD:-}" ]; then
	while IFS= read -r f; do if grep -q '// @' "$f"; then printf '%s\n' "$f"; fi; done < "$FILES_LIST" > "$TMP/annotated.txt"
	for l in annotated cases; do
		awk -v i="${HUNT_SHARD%/*}" -v n="${HUNT_SHARD#*/}" 'NR % n == i' "$TMP/$l.txt" > "$TMP/$l.shard"
	done
	mv "$TMP/annotated.shard" "$FILES_LIST"
	mv "$TMP/cases.shard" "$CASES_LIST"
fi

SCANNED=0
VERIFIED=0
VM_TESTED=0
SKIPPED_RAW=0
SKIPPED_BUILD=0
HITS=0
HITS_FILE="$TMP/hits.txt"
: > "$HITS_FILE"

while IFS= read -r f; do
	[ -n "$f" ] || continue
	grep -q '// @' "$f" || continue
	SCANNED=$((SCANNED + 1))

	wait_prover_idle
	rc=0
	# shellcheck disable=SC2086
	out="$("$BIN" -verify -vacuity $Z3FLAG -o "$TMP/check.vpr" "$f" 2>&1)" || rc=$?
	if [ "$rc" -ne 0 ]; then
		continue
	fi
	if ! printf '%s\n' "$out" | grep -qE '^(verified|conditional) [1-9][0-9]* '; then
		continue
	fi
	if isRawPremise "$out"; then
		SKIPPED_RAW=$((SKIPPED_RAW + 1))
		continue
	fi
	VERIFIED=$((VERIFIED + 1))

	labels="$(contractLabels "$f")"
	[ -n "$labels" ] || continue

	# Optional P1-2 mutation-strength pass over the same verified functions.
	# Report only: surviving broken copies measure promise strength, not failure.
	if [ "$DO_MUTATE" -eq 1 ]; then
		wait_prover_idle
		mlim=""
		[ "$MUTATE_LIMIT" -gt 0 ] 2>/dev/null && mlim="-mutate-limit $MUTATE_LIMIT"
		mjson="$TMP/mutate.json"
		# shellcheck disable=SC2086
		if "$BIN" -mutate -vacuity -only "$labels" -output-json $mlim $Z3FLAG "$f" >"$mjson" 2>/dev/null; then
			mstats="$(python3 -I - "$mjson" "$f" "$MUTATE_TMP" <<'PY'
import json, sys
jpath, src_file, out_path = sys.argv[1], sys.argv[2], sys.argv[3]
try:
    rep = json.load(open(jpath))
except Exception:
    print("0 0 0")
    sys.exit(0)
ev = int(rep.get("evaluated", 0))
ki = int(rep.get("killed", 0))
su = int(rep.get("survived", 0))
with open(out_path, "a") as out:
    for o in rep.get("outcomes") or []:
        if o.get("status") == "SURVIVED":
            prom = o.get("promise") or "(no ensures/nopanic promise)"
            out.write(f"SURVIVED\t{src_file}:{o.get('line', 0)}\t{o.get('func', '')}\t[{o.get('kind', '')}] {o.get('before', '')} -> {o.get('after', '')}\tpromise: {prom}\n")
print(f"{ev} {ki} {su}")
PY
			)"
			mev="$(printf '%s' "$mstats" | awk '{print $1}')"
			mki="$(printf '%s' "$mstats" | awk '{print $2}')"
			msu="$(printf '%s' "$mstats" | awk '{print $3}')"
			MUT_EVAL=$((MUT_EVAL + ${mev:-0}))
			MUT_KILLED=$((MUT_KILLED + ${mki:-0}))
			MUT_SURVIVED=$((MUT_SURVIVED + ${msu:-0}))
		fi
	fi

	work="$TMP/work"
	rm -rf "$work"
	mkdir -p "$work/pkg" "$work/deps"
	: > "$work/gnowork.toml"

	# Copy target file and same-package non-test siblings (e.g. m1/a.gno + b.gno).
	pkg="$(packageName "$f")"
	[ -n "$pkg" ] || continue
	cp "$f" "$work/pkg/"
	for sib in "$(dirname "$f")"/*.gno; do
		[ -f "$sib" ] || continue
		[ "$sib" = "$f" ] && continue
		case "$sib" in *_test.gno|*_oracle_test.gno|*.spec.gno) continue ;; esac
		if [ "$(packageName "$sib")" = "$pkg" ]; then
			cp "$sib" "$work/pkg/"
		fi
	done

	gen_rc=0
	"$ORACLE_BIN" -oracle -fuzz "$FUZZ" -seed "$SEED" -only "$labels" -o "$work/pkg/oracle_test.gno" "$f" >"$work/gen.out" 2>&1 || gen_rc=$?
	if [ "$gen_rc" -ne 0 ] || [ ! -f "$work/pkg/oracle_test.gno" ]; then
		continue
	fi
	grep -q 'func TestGnoproveOracle_' "$work/pkg/oracle_test.gno" || continue

	slug="$(printf '%s' "$f" | tr 'A-Z' 'a-z' | tr -cs 'a-z0-9_' '_' | sed 's/^_*//;s/_*$//')"
	mroot="p"
	for pf in "$work"/pkg/*.gno; do
		if [ -f "$pf" ] && usesRealm "$pf"; then
			mroot="r"
			break
		fi
	done
	printf 'module = "gno.land/%s/gnoprove/hunt/%s"\n\ngno = "0.9"\n' "$mroot" "$slug" > "$work/pkg/gnomod.toml"
	fixShortPkg "$work"
	if ! resolveDeps "$work" "$f"; then
		SKIPPED_BUILD=$((SKIPPED_BUILD + 1))
		continue
	fi

	vm_rc=0
	vm_out="$(cd "$work/pkg" && GNOHOME="$HOME_" perl -e 'my $p=fork; if(!$p){exec @ARGV} $SIG{ALRM}=sub{kill "KILL",$p}; alarm 60; waitpid($p,0); exit($?>>8)' "$GNOBIN" test -v . 2>&1)" || vm_rc=$?
	if [ "$vm_rc" -eq 0 ]; then
		VM_TESTED=$((VM_TESTED + 1))
		continue
	fi

	# Record any broken ensures or nopanic violation as one HIT line per function.
	broken="$(printf '%s\n' "$vm_out" | grep -E '^[[:space:]]*[A-Za-z_][A-Za-z0-9_.]*: (ensures .* does not hold on sample|nopanic violated)' || true)"
	if [ -n "$broken" ]; then
		VM_TESTED=$((VM_TESTED + 1))
		printf '%s\n' "$broken" | awk -v file="$f" '
		{
			line = $0
			sub(/^[[:space:]]*[^:]+:[0-9]+:[[:space:]]*/, "", line)
			fn = line
			sub(/:.*/, "", fn)
			if (!seen[fn]++) {
				printf "HIT\t%s\t%s\t%s\n", file, fn, line
			}
		}' > "$work/hits.one"
		while IFS= read -r hline; do
			[ -n "$hline" ] || continue
			printf '%s\n' "$hline"
			printf '%s\n' "$hline" >> "$HITS_FILE"
			HITS=$((HITS + 1))
		done < "$work/hits.one"
		if [ -n "$OUT_DIR" ]; then
			mkdir -p "$OUT_DIR/$slug"
			cp "$work/pkg/oracle_test.gno" "$OUT_DIR/$slug/"
			printf '%s\n' "$vm_out" > "$OUT_DIR/$slug/gno-test.out"
			printf '%s\n' "$out" > "$OUT_DIR/$slug/gnoprove.out"
		fi
	else
		SKIPPED_BUILD=$((SKIPPED_BUILD + 1))
	fi
done < "$FILES_LIST"

record_hit() {
	hline="$(printf 'HIT\t%s\t%s\t%s' "$1" "$2" "$3")"
	printf '%s\n' "$hline"
	printf '%s\n' "$hline" >> "$HITS_FILE"
	HITS=$((HITS + 1))
}

# Run declarative plumbing/flag soundness seeds (hunt.case descriptors).
while IFS= read -r cfile; do
	[ -n "$cfile" ] || continue
	cdir="$(dirname "$cfile")"
	mode=""; file=""; spec=""; func=""; manifest=""; slib=""
	while IFS='=' read -r k v; do
		case "$k" in
		mode) mode="$v" ;;
		file) file="$v" ;;
		spec) spec="$v" ;;
		func) func="$v" ;;
		manifest) manifest="$v" ;;
		slib) slib="$v" ;;
		esac
	done < "$cfile"
	SCANNED=$((SCANNED + 1))
	case "$mode" in
	sidecar_unattached)
		wait_prover_idle
		rc=0
		# shellcheck disable=SC2086
		out="$("$BIN" -spec "$cdir/$spec" -verify -vacuity $Z3FLAG -o "$TMP/case.vpr" "$cdir/$file" 2>&1)" || rc=$?
		if [ "$rc" -eq 0 ] || printf '%s\n' "$out" | grep -qE '^(verified|conditional) [0-9]+'; then
			record_hit "$cdir/$file" "$mode" "unattached sidecar contract in $spec was dropped instead of erroring (exit $rc)"
		fi
		;;
	func_filter_json)
		wait_prover_idle
		rc=0
		# shellcheck disable=SC2086
		out="$("$BIN" -func "$func" -verify -vacuity -output-json $Z3FLAG -o "$TMP/case.vpr" "$cdir/$file" 2>"$TMP/case.err")" || rc=$?
		bad_msg="$(python3 -I - "$out" <<'PY'
import json, sys
try:
    d = json.loads(sys.argv[1])
except Exception:
    print("")
    sys.exit(0)
if d.get("verdict") in ("verified", "conditional") and not d.get("scope"):
    print('JSON reports bare verdict="verified" with no scope field on -func filtered run')
else:
    print("")
PY
		)"
		if [ -n "$bad_msg" ]; then
			record_hit "$cdir/$file" "$mode" "$bad_msg"
		fi
		;;
	lean_manifest)
		rc=0
		out="$("$BIN" -lean-manifest "$cdir/$manifest" -o "$TMP/case.vpr" "$cdir/$file" 2>&1)" || rc=$?
		if printf '%s\n' "$out" | grep -qiE 'proved in Lean|Lean-proved'; then
			record_hit "$cdir/$file" "$mode" "fake Lean manifest relabelled premise as proved in Lean"
		fi
		;;
	cert_safety)
		wait_prover_idle
		rm -f "$TMP/case.cert.json"
		rc=0
		# shellcheck disable=SC2086
		out="$("$BIN" -cert "$TMP/case.cert.json" -safety $Z3FLAG -o "$TMP/case.vpr" "$cdir/$file" 2>&1)" || rc=$?
		if [ -f "$TMP/case.cert.json" ]; then
			bad_msg="$(python3 -I - "$TMP/case.cert.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))
res = d.get("result", {})
if res.get("verdict") == "PROVED" or "nothing assumed" in res.get("summary", ""):
    print(f'cert -safety claims {res.get("verdict")}: {res.get("summary")}')
else:
    print("")
PY
			)"
			if [ -n "$bad_msg" ]; then
				record_hit "$cdir/$file" "$mode" "$bad_msg"
			fi
		fi
		;;
	realms_func)
		wait_prover_idle
		rm -rf "$TMP/case-realms"
		rc=0
		# shellcheck disable=SC2086
		out="$("$BIN" -realms "$cdir" -func "$func" -verify -vacuity $Z3FLAG -o "$TMP/case-realms" 2>&1)" || rc=$?
		if printf '%s\n' "$out" | grep -qE '^(verified|conditional) [0-9]+ functions' || ! printf '%s\n' "$out" | grep -q '(filtered)'; then
			record_hit "$cdir" "$mode" "-realms -func $func printed unqualified verified verdict without (filtered)"
		fi
		;;
	strict_ai_symlink)
		rm -rf "$TMP/symroot"
		mkdir -p "$TMP/symroot"
		abs_slib="$(cd "$cdir/$slib" && pwd)"
		for sub in "$abs_slib"/*; do
			[ -e "$sub" ] || continue
			ln -s "$sub" "$TMP/symroot/$(basename "$sub")"
		done
		rc=0
		out="$("$BIN" -strict-ai -speclib "$TMP/symroot" -o "$TMP/case.vpr" "$cdir/$file" 2>&1)" || rc=$?
		if [ "$rc" -eq 0 ] || ! printf '%s\n' "$out" | grep -q '\[strict-ai:'; then
			record_hit "$cdir/$file" "$mode" "-strict-ai skipped symlinked -speclib module (exit $rc)"
		fi
		;;
	esac
done < "$CASES_LIST"

COMMIT="$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
SUMMARY="hunt.sh: commit=$COMMIT seed=$SEED fuzz=$FUZZ scanned=$SCANNED verified=$VERIFIED vm_tested=$VM_TESTED skipped_raw=$SKIPPED_RAW skipped_build=$SKIPPED_BUILD hits=$HITS"
if [ "$DO_MUTATE" -eq 1 ]; then
	MUT_SUMMARY="hunt.sh mutate (report only): evaluated=$MUT_EVAL killed=$MUT_KILLED survived=$MUT_SURVIVED"
	if [ -n "$MUTATE_REPORT" ]; then
		{
			echo "# $MUT_SUMMARY (commit=$COMMIT)"
			cat "$MUTATE_TMP"
		} > "$MUTATE_REPORT"
	else
		cat "$MUTATE_TMP" >&2
	fi
	echo "$MUT_SUMMARY" >&2
fi
echo "$SUMMARY" >&2
if [ -n "$OUT_DIR" ]; then
	{
		echo "$SUMMARY"
		[ "$DO_MUTATE" -eq 1 ] && echo "$MUT_SUMMARY"
		cat "$HITS_FILE"
	} > "$OUT_DIR/summary.txt"
fi

# HUNT_MIN=n: a run that tested fewer than n files on the VM found nothing out.
if [ "$VM_TESTED" -lt "${HUNT_MIN:-0}" ]; then
	echo "hunt.sh: FAIL: $VM_TESTED files tested on the VM, want at least $HUNT_MIN" >&2
	exit 1
fi
[ "$HITS" -eq 0 ]
