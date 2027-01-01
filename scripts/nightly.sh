#!/bin/sh
# Nightly property fuzz: -oracle's seeded samples run with `gno test` on the
# VM; a sample that breaks an ensures is a candidate false proof, kept under
# nightly-fail/. -inject runs the false run.want twins as if verified.
# The verified set is the prover's own per-function verdict, cached by content;
# -prove runs the prover for a file the cache does not hold.
set -u
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
GNOROOT=$GNO
export GNOROOT

seed=$(date -u +%Y%m%d)
n=3
limit=0
inject=
CACHEONLY=-cache-only
while [ $# -gt 0 ]; do
	case "$1" in
	-seed) seed=$2; shift 2 ;;
	-seed=*) seed=${1#-seed=}; shift ;;
	-n) n=$2; shift 2 ;;
	-n=*) n=${1#-n=}; shift ;;
	-limit) limit=$2; shift 2 ;;
	-limit=*) limit=${1#-limit=}; shift ;;
	-inject) inject=$2; shift 2 ;;
	-inject=*) inject=${1#-inject=}; shift ;;
	-inject-all) inject=ALL; shift ;;
	-prove) CACHEONLY=; shift ;;
	*) echo "usage: nightly.sh [-seed S] [-n N] [-limit K] [-inject FILE|-inject-all] [-prove]" >&2; exit 2 ;;
	esac
done

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
BIN=$TMP/gnoprove
go build -o "$BIN" . || exit 1
GNOBIN=${GNOBIN:-$TMP/gno}
[ -x "$GNOBIN" ] || go build -C "$GNO" -o "$GNOBIN" ./gnovm/cmd/gno || exit 1

# An offline package cache: the pinned tree's examples, laid out as a download
# is (the marker file says a package is already there). No network.
HOME_=$TMP/home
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
for d, _, files in os.walk(os.path.join(src, "gno.land")):
    if "gnomod.toml" not in files:
        continue
    pkg = os.path.relpath(d, src); to = os.path.join(mod, pkg); os.makedirs(to, exist_ok=True)
    for sub in (d, os.path.join(d, "filetests")):
        for f in (os.listdir(sub) if os.path.isdir(sub) else []):
            if os.path.isfile(os.path.join(sub, f)): shutil.copy(os.path.join(sub, f), to)
    addr = bech32(hashlib.sha256(("pkgPath:" + pkg).encode()).digest()[:20])
    open(os.path.join(mod, ".markers", addr), "w").close()
PY

faildir=nightly-fail/$(date -u +%Y%m%d)
listed=$(grep -vE '^[[:space:]]*(#|$)' run.want | awk '{print $1}' | sort -u)

sha() { if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | awk '{print $1}'; else sha256sum "$1" | awk '{print $1}'; fi; }
Z3FLAG=""
[ -n "${Z3:-}" ] && Z3FLAG="-z3 $Z3"
BINHASH=$(sha "$BIN")
CACHEDIR=${NIGHTLY_CACHE:-/tmp/gnoprove-nightly-$(id -u)}
mkdir -p "$CACHEDIR"
GATE=1
# run.sh's /tmp/prover-free marker is not used here: a scheduled nightly and
# a local run must share a machine with prover stages that do not hold it.
prover_acquire() { :; }
prover_release() { :; }
trap 'prover_release; rm -rf "$TMP"' EXIT

# oracleLabels lists the test-form labels of the contracts -oracle restates.
oracleLabels() { # file
	lab=$TMP/labels.gno
	rm -f "$lab"
	"$BIN" -oracle -o "$lab" "$1" >/dev/null 2>&1 || :
	[ -f "$lab" ] || return 0
	sed -n 's/^func TestGnoproveOracle_\([A-Za-z0-9_]*\)(t \*testing\.T).*/\1/p' "$lab" |
		grep -vx Premises | tr '\n' ' '
	rm -f "$lab"
}

# funcAt names the function whose body contains source line $2.
funcAt() { # file line
	awk -v L="$2" '
	/^func[ \t]/ {
		s = $0; sub(/^func[ \t]+/, "", s)
		if (substr(s, 1, 1) == "(") {
			r = s; sub(/^\(/, "", r); sub(/\).*/, "", r)
			n = r; sub(/^.*[ \t]/, "", n); sub(/^\*/, "", n)
			m = s; sub(/^\([^)]*\)[ \t]*/, "", m); sub(/[ \t(].*/, "", m)
			lab = n "_" m
		} else {
			n = s; sub(/[ \t(].*/, "", n); lab = n
		}
		cur = lab
	}
	NR == L { print cur }
	' "$1"
}

# labelIs matches a Gno function name to the name the prover uses: ident() adds
# `_g` on a keyword/prelude collision (Set -> Set_g), so try both spellings.
labelIs() { # gno-label prover-name
	case "$2" in "$1" | "${1}_g" | "${1}_g_g") return 0 ;; esac
	case "$1" in *_*) case "$2" in *"_$1") return 0 ;; esac ;; esac
	return 1
}

# verdict keeps only the labels the prover does not report failing: `.vpr@`
# and translation errors name a function, and NOTHING VERIFIED claims none.
# A cache miss is not a verdict: keep nothing and let the caller skip (A278).
verdict() { # file labels
	key=$BINHASH-$(sha "$1")
	cache=$CACHEDIR/$key
	if [ -f "$cache" ]; then cat "$cache"; return; fi
	labels=$2
	[ -z "$labels" ] && { : > "$cache"; return; }
	if [ "$GATE" = 0 ]; then printf '%s\n' "$labels"; return; fi
	prover_acquire
	rc=0
	OUT=$("$BIN" -verify -gate $CACHEONLY -partial $Z3FLAG -o "$TMP/gate.vpr" "$1" 2>&1) || rc=$?
	prover_release
	case "$OUT" in
	*"Cannot connect to the Docker"* | *"Unable to find image"* | *"pull access denied"* | *"command not found"* | *"executable file not found"*)
		GATE=0
		echo "prover: unavailable, so the verified set is not checked ($(printf '%s\n' "$OUT" | head -1))" >&2
		printf '%s\n' "$labels"; return ;;
	esac
	case "$OUT" in
	*"NOTHING VERIFIED"* | *"backend crashed"* | *"backend timed out"* | *"refused by the backend"*)
		: > "$cache"; return ;;
	esac
	if printf '%s\n' "$OUT" | grep -q 'CACHE MISS'; then
		printf '!cache-miss\n'
		return
	fi
	bad=$(printf '%s\n' "$OUT" | grep -vi warning | sed -n 's/.*: in \([A-Za-z0-9_.][A-Za-z0-9_.]*\): .*/\1/p' | sort -u)
	# A refused or assumed body was never proved: Do7d, (*T).Bump -> T_Bump.
	bad="$bad
$(printf '%s\n' "$OUT" | sed -n 's/^ASSUMED (body not translated[^:]*: //p' | tr -d '(*) ' | tr ',.' '\n_')"
	for ln in $(printf '%s\n' "$OUT" | grep -vi warning | awk -v f="$1" '
		index($0, f ":") == 1 {
			s = substr($0, length(f) + 2)
			if (s ~ /^[0-9]+:[0-9]+:/) { split(s, a, ":"); print a[1] }
		}' | sort -un); do
		n=$(funcAt "$1" "$ln")
		[ -n "$n" ] && bad="$bad
$n"
	done
	keep=
	for l in $labels; do
		hit=0
		for b in $bad; do
			if labelIs "$l" "$b"; then hit=1; break; fi
		done
		[ "$hit" = 0 ] && keep="$keep $l"
	done
	keep=${keep# }
	printf '%s\n' "$keep" > "$cache"
	printf '%s\n' "$keep"
}

restates() { grep -q 'func TestGnoproveOracle_' "$1"; }
packageName() { [ -f "$1" ] || return 0; sed -n 's/^package[[:space:]][[:space:]]*\([A-Za-z0-9_]*\).*/\1/p' "$1" | head -1; }
# verifiedList is the set the prover gate claims: the files run.sh hands to
# prove/provemsg with -verify. run.want's twins are subtracted by the caller.
verifiedList() {
	awk '
	/^[[:space:]]*(prove|provemsg)[[:space:]]/ {
		for (i = 2; i <= NF; i++)
			if ($i ~ /\.gno$/) print $i
	}' scripts/run.sh | sort -u
}
# usesRealm says the file needs the writable realm path: package-level state,
# an import under gno.land/r/, or a crossing/realm builtin.
usesRealm() { # file
	grep -qE '^[[:space:]]*var[[:space:](]' "$1" && return 0
	grep -qE '"gno\.land/r/' "$1" && return 0
	grep -qE '(^|[^A-Za-z0-9_])(cross|realm)[[:space:]]*\(' "$1" && return 0
	return 1
}
imports() {
	awk '
	/^[[:space:]]*import[[:space:]]*\(/ { inb = 1; next }
	inb && /^[[:space:]]*\)/ { inb = 0; next }
	inb && match($0, /"[^"]+"/) { print substr($0, RSTART + 1, RLENGTH - 2); next }
	/^[[:space:]]*import[[:space:]]+"/ { match($0, /"[^"]+"/); if (RLENGTH) print substr($0, RSTART + 1, RLENGTH - 2) }
	' "$1"
}
isbuild() {
	case "$1" in
	*"builtin identifiers cannot be shadowed"*) return 0 ;; # the VM loads no such package
	*"[setup failed]"* | *"code=gnoPreprocessError"* | *"code=gnoTypeCheckError"* | *"is not in std"* | *"is not available"* | *"error parsing"*) return 0 ;;
	esac
	printf '%s\n' "$1" | grep -qE '[1-9][0-9]* build errors'
}
breaksEnsure() { printf '%s\n' "$1" | grep -q 'does not hold on sample'; }
vacuousOut() { printf '%s\n' "$1" | grep -qE 'no sample (satisfies the requires|returned)'; }
hasPanic() { printf '%s\n' "$1" | grep -q '^panic: '; }
realmPanic() { printf '%s\n' "$1" | grep -q 'external-realm object'; }
fixShortPkg() { # work: Gno rejects a one-character package name
	for g in "$1"/pkg/*.gno; do
		[ -f "$g" ] || continue
		old=$(packageName "$g")
		printf '%s' "$old" | grep -qE '^[a-z][a-z0-9_]+$' && continue
		OLDPKG=$old NEWPKG="${old}x"
		export OLDPKG NEWPKG
		perl -pi -e 's/^package \Q$ENV{OLDPKG}\E\s*$/package $ENV{NEWPKG}/' "$g" 2>/dev/null || :
	done
}

rewriteImport() { # old new alias root
	OLD=$1 NEW=$2 ALIAS=$3
	export OLD NEW ALIAS
	# keep an explicit alias, and give a bare import one: fixtures use package
	# names like `b`, which Gno rejects, so the module renames and aliases it.
	find "$4" -name '*.gno' -exec perl -pi -e '
		s/\bimport(\s+)"\Q$ENV{OLD}\E"/import$1$ENV{ALIAS} "$ENV{NEW}"/g;
		s/(\b[A-Za-z_][A-Za-z0-9_]*\s+)"\Q$ENV{OLD}\E"/$1"$ENV{NEW}"/g;
		s{"\Q$ENV{OLD}\E"}{$ENV{ALIAS} "$ENV{NEW}"}g;
	' {} + 2>/dev/null || :
}

# resolve copies each imported fixture into the workspace as a gno.land module
# so the VM can build the twin; an unresolvable path makes the twin unbuildable.
resolve() { # work
	changed=1
	while [ "$changed" = 1 ]; do
		changed=0
		for g in "$1"/pkg/*.gno "$1"/deps/*/*.gno; do
			[ -f "$g" ] || continue
			for ip in $(imports "$g"); do
				case "$ip" in
				*/*) : ;;
				*) continue ;; # stdlib
				esac
				[ -d "$GNO/gnovm/stdlibs/$ip" ] && continue # a shipped stdlib path
				case "$ip" in gno.land/p/gnoprove/deps/*) continue ;; esac
				fix=
				for root in testdata/p "$(dirname "$SRC")/p"; do
					if [ -d "$root/$ip" ]; then fix=$root/$ip; break; fi
				done
				if [ -n "$fix" ]; then
					slug=$(printf '%s' "$ip" | tr '/.' '__')
					new="gno.land/p/gnoprove/deps/$slug"
					mkdir -p "$1/deps/$slug"
					cp "$fix"/*.gno "$1/deps/$slug/" 2>/dev/null || :
					rm -f "$1/deps/$slug"/*_test.gno
					# Gno's preprocessor rejects a typed alias to a pointer
					# (a recursive fixture); a defined type is accepted.
					find "$1/deps/$slug" -name '*.gno' -exec perl -pi -e 's/^type (\w+) = (\*.*)$/type $1 $2/' {} + 2>/dev/null || :
					first=$(ls "$1/deps/$slug"/*.gno 2>/dev/null | head -1)
					if [ -z "$first" ]; then
						REASON="unresolved import $ip"
						return 1
					fi
					oldpkg=$(packageName "$first")
					newpkg=$oldpkg
					if ! printf '%s' "$oldpkg" | grep -qE '^[a-z][a-z0-9_]+$'; then
						newpkg="${oldpkg}x"
						OLDPKG=$oldpkg NEWPKG=$newpkg
						export OLDPKG NEWPKG
						find "$1/deps/$slug" -name '*.gno' -exec perl -pi -e 's/^package \Q$ENV{OLDPKG}\E\s*$/package $ENV{NEWPKG}/' {} + 2>/dev/null || :
					fi
					printf 'module = "%s"\n\ngno = "0.9"\n' "$new" > "$1/deps/$slug/gnomod.toml"
					rewriteImport "$ip" "$new" "$oldpkg" "$1"
					changed=1
				elif [ "${ip#gno.land/}" != "$ip" ]; then
					: # the offline GNOHOME resolves it
				else
					REASON="unresolved import $ip"
					return 1
				fi
			done
		done
	done
	return 0
}

# prepare builds one workspace: the file under test in pkg/, its imports in
# deps/, the seeded oracle test, and a gnowork.toml tying them together.
prepare() { # file fuzz work [only]
	SRC=$1
	rm -rf "$3"; mkdir -p "$3/pkg" "$3/deps"
	: > "$3/gnowork.toml"
	cp "$1" "$3/pkg/"
	id=$(printf '%s' "$1" | tr '/.' '__')
	root=p
	usesRealm "$1" && root=r
	printf 'module = "gno.land/%s/gnoprove/nightly/%s"\n\ngno = "0.9"\n' "$root" "$id" > "$3/pkg/gnomod.toml"
	only=
	[ -n "${4:-}" ] && only="-only $(printf '%s' "${4# }" | tr ' ' ',')"
	# shellcheck disable=SC2086
	"$BIN" -oracle -fuzz "$2" -seed "$seed" $only -o "$3/pkg/oracle_test.gno" "$1" > "$3/gen.out" 2>&1 || :
	[ -f "$3/pkg/oracle_test.gno" ] || return 2
	restates "$3/pkg/oracle_test.gno" || return 3
	fixShortPkg "$3"
	resolve "$3" || return 4
	return 0
}

# addSiblings adds the same-package files a multi-file package needs, after a
# target-only build reported undefined symbols (A260).
addSiblings() { # work src
	SRC=$2
	pkg=$(packageName "$2")
	for g in "$(dirname "$2")"/*.gno; do
		case "$g" in *_test.gno) continue ;; esac
		[ -f "$g" ] || continue
		[ "$g" = "$2" ] && continue
		[ "$(packageName "$g")" = "$pkg" ] && cp "$g" "$1/pkg/"
	done
	fixShortPkg "$1"
	resolve "$1"
}

# runpkg runs the workspace's test package on the VM, bounded by a watchdog.
runpkg() { # work
	RC=0
	OUT=$(cd "$1/pkg" && GNOHOME="$HOME_" perl -e 'my $p=fork; if(!$p){exec @ARGV} $SIG{ALRM}=sub{kill "KILL",$p}; alarm 120; waitpid($p,0); exit($?>>8)' "$GNOBIN" test . 2>&1) || RC=$?
}

# caught says the run.want method's own test failed, not some other test.
# A VM panic aborts before gno prints the `--- FAIL:` line, so the test name
# in the panic's stack, next to a broken ensures, also counts.
caught() { # out file
	for m in $(awk -v f="$2" '$1 == f { for (i = 2; i <= NF; i++) { sub(/\?$/, "", $i); print $i } }' run.want); do
		printf '%s\n' "$1" | grep -q -- "--- FAIL: TestGnoproveOracle_$m" && return 0
		printf '%s\n' "$1" | grep -q -- "failed: \"TestGnoproveOracle_$m\"" && return 0
		if printf '%s\n' "$1" | grep -q 'does not hold on sample' &&
			printf '%s\n' "$1" | grep -q -- "TestGnoproveOracle_$m"; then
			return 0
		fi
	done
	return 1
}

missReason() { # out
	if isbuild "$1"; then echo "not VM-buildable"; return; fi
	if breaksEnsure "$1"; then echo "another function's sample failed, not the twin's"; return; fi
	if hasPanic "$1"; then echo "panicked outside the twin's contract"; return; fi
	if vacuousOut "$1"; then echo "requires never held on any sample"; return; fi
	echo "sample space: no single-call sample breaks the contract"
}

keepFail() { # work file
	mkdir -p "$faildir"
	tag=$(printf '%s' "$2" | tr '/' '_')
	cp "$1/pkg/oracle_test.gno" "$faildir/${tag}_test.gno"
	printf 'seed: %s\nfile: %s\n' "$seed" "$2" > "$faildir/${tag}_seed.txt"
}

if [ -n "$inject" ]; then
	if [ "$inject" = ALL ]; then files=$listed; else files=$inject; fi
	caughtn=0; restatable=0; excluded=0; notrest=0; missed=
	for f in $files; do
		[ -f "$f" ] || { echo "inject: no such file $f" >&2; continue; }
		prepare "$f" "$n" "$TMP/inj"
		rc=$?
		if [ "$rc" -eq 2 ] || [ "$rc" -eq 3 ]; then notrest=$((notrest + 1)); continue; fi
		if [ "$rc" -eq 4 ]; then
			excluded=$((excluded + 1))
			echo "inject: excluded $f ($REASON)"
			continue
		fi
		runpkg "$TMP/inj"
		if printf '%s' "$OUT" | grep -qE 'undefined:|code=gnoTypeCheckError'; then
			addSiblings "$TMP/inj" "$f" && runpkg "$TMP/inj"
		fi
		if isbuild "$OUT"; then
			excluded=$((excluded + 1))
			echo "inject: excluded $f (not VM-buildable: $(printf '%s' "$OUT" | grep -m1 -E 'error|FAIL' || echo build failed))"
			continue
		fi
		restatable=$((restatable + 1))
		if caught "$OUT" "$f"; then
			caughtn=$((caughtn + 1))
		else
			missed="$missed
$f ($(missReason "$OUT"))"
		fi
	done
	echo "inject: $caughtn caught of $restatable restatable"
	echo "inject: $excluded unbuildable, $notrest not restatable"
	[ -n "$missed" ] && printf 'missed:%s\n' "$missed"
	exit 0
fi

echo "seed: $seed"
verified=$(verifiedList)
failed=0; passed=0; vacuous=0; skipped=0; tried=0; cachemiss=0
fnfuzz=0; fnunver=0; fnrw=0
for f in $verified; do
	if [ "$limit" -gt 0 ] && [ "$tried" -ge "$limit" ]; then break; fi
	tried=$((tried + 1))
	[ -f "$f" ] || { skipped=$((skipped + 1)); echo "skip $f (no such file)"; continue; }
	labels=$(oracleLabels "$f")
	if [ -z "$labels" ]; then
		skipped=$((skipped + 1)); echo "skip $f (no restatable contract)"; continue
	fi
	# A281: a run.want twin is not dead, only its row's methods are false; drop
	# those and fuzz the rest, so one known-bad function no longer hides a file.
	rw=$(awk -v f="$f" '$1 == f { for (i = 2; i <= NF; i++) { sub(/\?$/, "", $i); print $i } }' run.want)
	if [ -n "$rw" ]; then
		kept=
		for l in $labels; do
			hit=0
			for r in $rw; do
				if labelIs "$l" "$r"; then hit=1; break; fi
			done
			[ "$hit" = 1 ] && fnrw=$((fnrw + 1)) || kept="$kept $l"
		done
		labels=${kept# }
		if [ -z "$labels" ]; then
			skipped=$((skipped + 1))
			echo "skip $f (every restatable contract is a run.want method)"
			continue
		fi
	fi
	nlabels=$(printf '%s\n' $labels | wc -w | tr -d ' ')
	vlabels=$(verdict "$f" "$labels")
	if [ "$vlabels" = '!cache-miss' ]; then
		skipped=$((skipped + 1)); cachemiss=$((cachemiss + 1)); echo "skip $f: cache miss"; continue
	fi
	# A cached verdict may predate the run.want filter, so re-apply it.
	if [ -n "$rw" ] && [ -n "$vlabels" ]; then
		kept=
		for l in $vlabels; do
			hit=0
			for r in $rw; do
				if labelIs "$l" "$r"; then hit=1; break; fi
			done
			[ "$hit" = 0 ] && kept="$kept $l"
		done
		vlabels=${kept# }
	fi
	if [ -z "$vlabels" ]; then
		skipped=$((skipped + 1)); fnunver=$((fnunver + nlabels))
		echo "skip $f (not verified)"; continue
	fi
	nvlabels=$(printf '%s\n' $vlabels | wc -w | tr -d ' ')
	fnfuzz=$((fnfuzz + nvlabels)); fnunver=$((fnunver + nlabels - nvlabels))
	prepare "$f" "$n" "$TMP/run" "$vlabels"
	rc=$?
	if [ "$rc" -eq 2 ]; then
		skipped=$((skipped + 1)); echo "skip $f (refused: cannot restate the file)"; continue
	fi
	if [ "$rc" -eq 3 ]; then
		skipped=$((skipped + 1)); echo "skip $f (no restatable contract)"; continue
	fi
	if [ "$rc" -eq 4 ]; then
		skipped=$((skipped + 1)); echo "skip $f (not VM-buildable: $REASON)"; continue
	fi
	runpkg "$TMP/run"
	if printf '%s' "$OUT" | grep -qE 'undefined:|code=gnoTypeCheckError'; then
		addSiblings "$TMP/run" "$f" && runpkg "$TMP/run"
	fi
	if isbuild "$OUT"; then
		skipped=$((skipped + 1))
		echo "skip $f (not VM-buildable: $(printf '%s' "$OUT" | grep -m1 -E 'error|FAIL' || echo build failed))"
		continue
	fi
	if realmPanic "$OUT"; then
		skipped=$((skipped + 1))
		echo "skip $f (VM realm limitation: an opaque call mutates an imported package's state)"
		continue
	fi
	# A274: any ensures break or panic is FAIL, even when another test is
	# vacuous; only a run whose failures are the vacuous prober is vacuous.
	if breaksEnsure "$OUT" || hasPanic "$OUT"; then
		failed=$((failed + 1)); echo "FAIL $f"
		keepFail "$TMP/run" "$f"
		continue
	fi
	if vacuousOut "$OUT"; then
		vacuous=$((vacuous + 1)); echo "vacuous $f"; continue
	fi
	if [ "$RC" -ne 0 ]; then
		failed=$((failed + 1)); echo "FAIL $f"
		keepFail "$TMP/run" "$f"
		continue
	fi
	passed=$((passed + 1)); echo "ok $f"
done
total=$((passed + failed + vacuous + skipped))
gate=$((passed + failed + vacuous + cachemiss))
echo "nightly: $fnfuzz functions fuzzed, $fnunver not verified, $fnrw run.want methods skipped"
echo "nightly: $cachemiss of $gate files reached the verdict check with a cache miss"
echo "nightly: $failed failed, $passed passed, $vacuous vacuous, $skipped skipped"
# A green run needs a pass, no failure, and a mostly warm verdict cache: a
# cold cache would otherwise report success while checking nothing (A278).
# A280: the miss rate is over files that reached the verdict check, not all.
bad=0
[ "$failed" -eq 0 ] || bad=1
[ "$passed" -gt 0 ] || bad=1
[ "$cachemiss" -gt 0 ] && [ $((cachemiss * 10)) -gt "$gate" ] && bad=1
exit "$bad"
