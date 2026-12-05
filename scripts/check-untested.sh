#!/bin/sh
# Every premise a certificate leaves untested (result.premises) is either
# tested by an oracle -- and so in premisesTested -- or listed in
# oracle/ALLOW as `<premise> -- <why no VM test can state it>`.
# Certificates: testdata/certs/*.json, the shipped corpus/*.cert.json,
# and one per corpus excerpt and examples file, cached by source and prover
# hash (the prover is slow).
set -eu
cd "$(dirname "$0")/.."
# -core: classify every premise of oracle/CORE's certificates and ratchet
# against oracle/CORE-GAPS. The package set is pinned in oracle/CORE-PKGS.
# -recheck, and -recheck-one <cert>, re-run the prover on the certificates.
# -recheck-one is the -core path for a single certificate.
if [ "${1:-}" = -recheck-one ]; then
	set -- -core "$@"
fi
if [ "${1:-}" = -core ]; then
	shift
	recheck=0
	recheck_one=
	while [ "$#" -gt 0 ]; do
		case "$1" in
			-recheck) recheck=1 ;;
			-recheck-one)
				[ "$#" -ge 2 ] || { echo "check-untested: -recheck-one needs a certificate" >&2; exit 1; }
				recheck_one=$2
				shift
				;;
			*)
				echo "check-untested: unknown -core flag: $1" >&2; exit 1 # check:args
				;;
		esac
		shift
	done
	python3 -I - oracle/CORE oracle/CORE-PKGS oracle/CORE-GAPS oracle/ALLOW <<'PY'
import glob, hashlib, json, os, re, sys

core, pkgsf, gapsf, allowf = sys.argv[1:5]

def die(msg):
    print(msg, file=sys.stderr)
    sys.exit(1)

def src_hash(paths):
    h = hashlib.sha256()
    for p in sorted(paths):
        data = open(p, "rb").read()
        h.update(("%s\n%d\n" % (os.path.basename(p), len(data))).encode())
        h.update(data)
    return "sha256:" + h.hexdigest()

# A certificate's package is its path minus corpus/, cut after /v<N>, so
# corpus/.../avl/v0/whole/avl.cert.json is gno.land/p/nt/avl/v0; without a
# version segment the holding directory is the package.
def cert_pkg(path):
    p = path[len("corpus/"):] if path.startswith("corpus/") else path
    parts = p.split("/")
    for i, s in enumerate(parts):
        if re.fullmatch(r"v\d+", s):
            return "/".join(parts[:i + 1])
    return "/".join(parts[:-1])

# The names the oracles actually name: their test functions, their filetests,
# and the clauses quoted above the ifs that exercise them, mangled the way a
# certificate prints them (banker_Banker_GetCoin, gno0p9_realm_IsCode).
def oracle_names():
    names = set()
    for f in sorted(glob.glob("oracle/*/*_test.gno")):
        src = open(f, errors="replace").read()
        for m in re.finditer(r"(?m)^func\s+(Test[A-Za-z0-9_]+)\s*\(", src):
            names.add(m.group(1))
        for m in re.finditer(r"(?m)^[ \t]*//[ \t]*assume\b[^\n]*", src):
            s = re.sub(r"^[ \t]*//[ \t]*assume[ \t]+", "", m.group(0)).strip()
            s = re.sub(r"^(?:pure[ \t]+)?func[ \t]+", "", s, count=1)
            if s.startswith("("):
                close = s.find(")")
                if close < 0:
                    continue
                recv = s[1:close].strip()
                rest = s[close + 1:].strip()
                method = rest.split("(")[0].strip()
                fields = recv.split()
                typ = fields[-1].lstrip("*") if fields else ""
                if "." in typ:
                    pkg, typ = typ.rsplit(".", 1)
                else:
                    pkg = "gno0p9"  # the builtin realm/address package
                if pkg and typ and method:
                    names.add(pkg + "_" + typ + "_" + method)
                    names.add(typ + "_" + method)
            else:
                fn = s.split("(")[0].strip()
                if "." in fn:
                    pkg, fn = fn.rsplit(".", 1)
                    names.add(pkg + "_" + fn)
                else:
                    names.add(fn)
    for root, _, files in os.walk("oracle"):
        for f in files:
            if f.endswith("_filetest.gno"):
                names.add(f[:-len("_filetest.gno")])
                names.add(f)
    return names

# The clause cert.go's splitPremises reads (oracleClauses): an oracle quotes
# it in comments directly above the if that exercises it.
not_nil_suffix = " is not nil (errors.New never returns it)"
not_nil_clause = ["assume func errors.New(text string) error", "ensures result != nil"]

def clause_method(head):
    _, sep, rest = head.partition("func ")
    if not sep:
        return ""
    if rest.startswith("("):
        close = rest.find(")")
        if close < 0:
            return ""
        rest = rest[close + 1:]
    name, paren, _ = rest.strip().partition("(")
    return name.rsplit(".", 1)[-1] if paren else ""

def oracle_notnil():
    src = ""
    for f in sorted(glob.glob("oracle/*/*_test.gno")):
        src += open(f, errors="replace").read() + "\n"
    lines = src.split("\n")
    i = 0
    while i < len(lines):
        s = lines[i].strip()
        if not (s.startswith("// ") and s[3:].startswith("assume ")):
            i += 1
            continue
        head = s[3:]
        clause = [head]
        j = i + 1
        while j < len(lines):
            rest = lines[j].strip()
            if not rest.startswith("//") or not rest[2:].startswith("  "):
                break
            clause.append(rest[2:].strip())
            j += 1
        nxt = lines[j].strip() if j < len(lines) else ""
        m = clause_method(head)
        if m and nxt.startswith("if ") and "." + m + "(" in nxt and clause == not_nil_clause:
            return True
        i = j
    return False

names = oracle_names()

allow = {}
for line in open(allowf):
    line = line.rstrip("\n")
    if not line.strip() or line.startswith("#"):
        continue
    premise, sep, why = line.partition(" -- ")
    if sep and premise.strip() and why.strip():
        allow[premise.strip()] = why.strip()

# A VM citation names a txtar or filetest under this repo's oracle/ or the
# pinned gno checkout, never any path that merely exists.
gnoroot = os.path.realpath(os.environ.get("GNO") or os.environ.get("GNOROOT") or "../gno")

def under(path, root):
    real, base = os.path.realpath(path), os.path.realpath(root)
    return real == base or real.startswith(base + os.sep)

def vm_ok(path):
    if not path or not os.path.isfile(path):
        return False
    if not (path.endswith(".txtar") or path.endswith("_filetest.gno")):
        return False
    if not (under(path, "oracle") or under(path, gnoroot)):
        return False  # check:vm-location
    return True

# A `# not certified:` line is a claim about one corpus certificate: a FAILED
# message must agree with its verdict, summary and source hash, and a refusal
# must quote a real corpus file. Neither claim is trusted otherwise.
notcert_docs = None
def notcert_certs(pkg):
    global notcert_docs
    if notcert_docs is None:
        notcert_docs = []
        for p in glob.glob("corpus/**/*.cert.json", recursive=True):
            try:
                notcert_docs.append((p, json.load(open(p))))
            except (OSError, ValueError):
                continue
    return [p for p, d in notcert_docs
            if cert_pkg(p) == pkg and (d.get("package") or {}).get("scope") == "package"]

def notcert_refusal(msg, pkg):
    m = re.match(r"^(\S+):(\d+): ", msg)
    if m is None:
        return False
    path, n = m.group(1), int(m.group(2))
    if not path.endswith(".gno") or ".." in path.split("/"):
        return False
    if not os.path.isfile(path) or not under(path, os.path.join("corpus", pkg)):
        return False
    return 1 <= n <= sum(1 for _ in open(path))

# CORE first: the package set is pinned before any certificate is trusted.
entries = []
for line in open(core):
    line = line.rstrip("\n")
    if not line.strip():
        continue
    if line.startswith("# not certified:"):
        rest = line[len("# not certified:"):].strip()
        entries.append(("not certified: " + rest, "uncert", rest.split(" — ")[0].strip(), None))
        continue
    if line.startswith("#"):
        continue
    if os.path.isabs(line) or ".." in line.split("/"):
        die("core: oracle/CORE: a certificate path must be relative and may not contain `..`: " + line)  # check:core-path
    entries.append((line, "cert", cert_pkg(line), line))
if not entries:
    die("core: oracle/CORE has no package lines")
got = sorted(e[2] for e in entries)
want = [l.strip() for l in open(pkgsf) if l.strip() and not l.startswith("#")]
if got != sorted(want): die("core: the packages in oracle/CORE differ from oracle/CORE-PKGS: core %s, pinned %s" % (", ".join(got) or "(none)", ", ".join(sorted(want)) or "(none)"))  # check:package-set

# Every CORE-GAPS gap written `allow` or `untested` cites what keeps it
# untested: a `vm:` test path, or `vm: none — <why no VM test can state it>`.
known = set()
declared = []
for n, line in enumerate(open(gapsf), 1):
    line = line.rstrip("\n")
    if not line.strip() or line.startswith("#"):
        continue
    if line.startswith(("allow ", "untested ")):
        m = re.search(r"\bvm:\s*(.*)$", line)
        if m is None: die("core: oracle/CORE-GAPS:%d: `%s` has no vm: citation" % (n, line))  # check:vm-gaps
        why = m.group(1).strip() if m else ""
        if not why: die("core: oracle/CORE-GAPS:%d: `%s` has an empty vm: citation" % (n, line))  # check:vm-citation
        if why == "none" or (why.startswith("none") and " — " not in why): die("core: oracle/CORE-GAPS:%d: `%s` says vm: none without why no test can state it" % (n, line))  # check:vm-citation
        if not why.startswith("none") and not vm_ok(why): die("core: oracle/CORE-GAPS:%d: `%s` cites vm: %s, which is neither `none — <why>` nor an existing test path under oracle/ or the gno checkout" % (n, line, why))  # check:vm-cite
        key = line[:m.start()].rstrip() if m else line
    else:
        key = line.rstrip()
    known.add(key)
    declared.append((n, key))

out, tested, allowvm, plain, untested, uncert = [], 0, 0, 0, 0, 0
for raw, kind, pkg, path in entries:
    if kind == "uncert":
        msg = raw.split(" — ", 1)[1].strip() if " — " in raw else ""
        if msg.startswith("FAILED: "):
            certs = notcert_certs(pkg)
            if len(certs) != 1:
                die("core: oracle/CORE: %r has %d package-scope corpus certificates; a FAILED message needs exactly one" % (raw, len(certs)))  # check:notcert-cert
            cpath = certs[0]
            cdoc = json.load(open(cpath))
            cpkg = cdoc.get("package") or {}
            jp = cpkg.get("path") or ""
            covered = jp
            if jp.startswith("(unnamed source at ") and jp.endswith(")"):
                covered = cert_pkg(jp[len("(unnamed source at "):-1])
            if covered != pkg:
                die("core: %s: certificate names package %s, not the FAILED line's package %s" % (cpath, jp or "(none)", pkg))  # check:notcert-cert
            cres = cdoc.get("result") or {}
            if cres.get("verdict") != "FAILED":
                die("core: %s: result.verdict is %r; a `# not certified: ... FAILED:` line needs a FAILED certificate" % (cpath, cres.get("verdict")))  # check:notcert-verdict
            if cres.get("summary") != msg[len("FAILED: "):]:
                die("core: %s: result.summary %r is not the `FAILED: ...` summary in oracle/CORE: %r" % (cpath, cres.get("summary"), msg[len("FAILED: "):]))  # check:notcert-summary
            csrc = cpkg.get("source") or []
            if not csrc:
                die("core: %s: package.source is empty" % cpath)  # check:notcert-hash
            for s in csrc:
                if not os.path.isfile(s):
                    die("core: %s: package.source file is missing: %s" % (cpath, s))  # check:notcert-hash
            got_hash = src_hash(csrc)
            if cpkg.get("srcHash") != got_hash:
                die("core: %s: package.srcHash %s does not match the source's %s; the certificate is stale" % (cpath, cpkg.get("srcHash"), got_hash))  # check:notcert-hash
        elif not notcert_refusal(msg, pkg):
            die("core: oracle/CORE: %r is neither a FAILED message nor a `corpus/%s/<file>.gno:<n>: ` refusal at a real line" % (raw, pkg))  # check:notcert-refusal
        out.append(raw)
        uncert += 1
        continue
    if not os.path.isfile(path):
        die("core: certificate missing: " + path)
    doc = json.load(open(path))
    res = doc.get("result")
    if res is None:
        die("core: " + path + ": result is null")
    pkgdoc = doc.get("package") or {}
    if pkgdoc.get("scope") != "package":
        die("core: %s: package.scope is %r; a CORE certificate proves a whole package, not an excerpt" % (path, pkgdoc.get("scope")))  # check:core-excerpt
    jp = pkgdoc.get("path") or ""
    if jp.startswith("(unnamed source at ") and jp.endswith(")"):
        covered = cert_pkg(jp[len("(unnamed source at "):-1])
    else:
        covered = jp
    if covered != pkg: die("core: %s: certificate names package %s, but oracle/CORE pins %s; it covers only the package its JSON names" % (path, jp or "(none)", pkg))  # check:cert-pkg
    srcs = pkgdoc.get("source") or []
    if not srcs:
        die("core: " + path + ": package.source is empty")
    for s in srcs:
        if not os.path.isfile(s):
            die("core: " + path + ": source missing: " + s)
    got_hash = src_hash(srcs)
    if pkgdoc.get("srcHash") != got_hash: die("core: %s: package.srcHash %s does not match the source's %s" % (path, pkgdoc.get("srcHash"), got_hash))  # check:src-hash
    verdict = res.get("verdict")
    if verdict is None or verdict == "FAILED": die("core: %s: result.verdict is %s; a failing certificate proves nothing, so list the package as `# not certified:`" % (path, verdict))  # check:verdict
    if verdict not in ("PROVED", "PARTIAL"): die("core: %s: result.verdict %r is not one of PROVED or PARTIAL; a certificate that proves nothing is `# not certified:`" % (path, verdict))  # check:verdict-known
    proved = res.get("proved") or []
    if not proved: die("core: %s: result.proved is empty; a certificate that proves no function proves nothing, so list the package as `# not certified:`" % path)  # check:proved-empty
    for f in proved:
        if not isinstance(f, str) or not f.strip(): die("core: %s: result.proved has an empty or non-string entry; a certificate that proves nothing is `# not certified:`" % path)  # check:proved-strings
    ok = res.get("premisesTested") or []
    for p in ok:
        if p.endswith(not_nil_suffix) and oracle_notnil(): out.append("tested " + p); tested += 1; continue  # check:premise-notnil
        if p.startswith("vm:"):
            if not vm_ok(p[len("vm:"):].strip()): die("core: %s: premisesTested vm: path is not an existing *_filetest.gno or .txtar under oracle/ or the gno checkout: %s" % (path, p))  # check:premise-vm
        elif "/" in p or p.endswith(".gno") or p.endswith(".txtar"):
            if not os.path.isfile(p): die("core: %s: premisesTested names no existing test file or vm: path: %s" % (path, p))  # check:premises-tested
        elif p not in names: die("core: %s: premisesTested names no oracle test function or quoted clause: %s" % (path, p))  # check:premise-bare
        out.append("tested " + p)
        tested += 1
    seen = set(ok)
    for p in res.get("premises") or []:
        if p in seen:
            continue
        seen.add(p)
        if p in allow:
            m = re.search(r"\bvm:\s*(\S+)", allow[p])
            if m and vm_ok(m.group(1)):
                out.append("allow-vm " + p)
                allowvm += 1
            elif not m:
                out.append("allow " + p)
                plain += 1
            else:
                out.append("untested " + p)
                untested += 1
        else:
            out.append("untested " + p)
            untested += 1
print("\n".join(out))
print("core: %d tested, %d allow-vm, %d allow, %d untested, %d not certified"
      % (tested, allowvm, plain, untested, uncert))
gaps = sorted(l for l in out if l.startswith(("allow ", "untested ", "not certified:")))
new = [l for l in gaps if l not in known]
if new:
    for l in new:
        print("NEW gap: " + l)
    print("ratchet: %d new gap(s); add them to oracle/CORE-GAPS" % len(new))
    sys.exit(1)
for n, key in declared:
    if key not in gaps:
        die("core: oracle/CORE-GAPS:%d: `%s` is a gap no CORE certificate produces; delete it" % (n, key))  # check:stale-gap
print("ratchet: %d gaps left" % len(gaps))
PY
	if [ "$recheck" = 1 ] || [ -n "$recheck_one" ]; then
		Z3=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin
		[ -d "$Z3" ] || Z3=
		list=$(mktemp)
		trap 'rm -f "$list"' EXIT
		if [ -n "$recheck_one" ]; then
			printf '%s\n' "$recheck_one" > "$list"
		else
			python3 -I - oracle/CORE "$list" <<'PY'
import sys
rows = [l.rstrip("\n") + "\n" for l in open(sys.argv[1])
        if l.strip() and not l.startswith("#")]
open(sys.argv[2], "w").writelines(rows)
PY
		fi
		if [ ! -s "$list" ]; then
			echo "core: rechecked 0 of 0 certificates: oracle/CORE certifies nothing, so there is nothing to recheck"
			exit 0
		fi
		if [ -n "${GNOPROVE_CORE_PROVER:-}" ]; then
			gp=$GNOPROVE_CORE_PROVER
		else
			go build -o gnoprove .
			gp=./gnoprove
			until [ -e /tmp/prover-free ] &&
				[ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -c . || true)" = 0 ]; do
				sleep 5
			done
			rm -f /tmp/prover-free
			trap 'rm -f "$list"; touch /tmp/prover-free' EXIT
		fi
		n=0
		total=0
		while IFS= read -r c; do
			[ -n "$c" ] || continue
			total=$((total + 1))
			d=$(dirname "$c")
			flags=
			[ -d "$d/spec" ] && flags="$flags -speclib $d/spec"
			[ -n "$Z3" ] && flags="$flags -z3 $Z3"
			# An excerpt rechecks the one file it names; its directory holds
			# files the certificate never claimed. A package-scope cert
			# rechecks the directory, so an extra .gno there differs.
			pair=$(python3 -I - "$c" <<'PY'
import json, os, sys
try:
    doc = json.load(open(sys.argv[1]))
except (OSError, ValueError):
    doc = {}
pkg = doc.get("package") or {}
srcs = [s for s in (pkg.get("source") or []) if os.path.isfile(s)]
src = srcs[0] if pkg.get("scope") == "excerpt" and len(srcs) == 1 else ""
args = (doc.get("prover") or {}).get("args") or []
ok = "0" if pkg.get("scope") == "excerpt" and "-excerpt=true" not in args else "1"
print("%s %s" % (src, ok))
PY
			)
			own=${pair% *}
			excerpt_ok=${pair#* }
			srcarg=$d
			if [ -n "$own" ]; then srcarg=$own; fi # check:recheck-scope
			[ "$excerpt_ok" = 1 ] || { echo "core: scope/args mismatch: $c names an excerpt but prover.args lacks -excerpt=true" >&2; exit 1; } # check:recheck-excerpt-arg
			# shellcheck disable=SC2086
			"$gp" -partial -recheck "$c" $flags "$srcarg" || { echo "core: -recheck differs: $c" >&2; exit 1; } # check:recheck
			n=$((n + 1))
		done < "$list"
		echo "core: rechecked $n of $total certificates"
	fi
	exit 0
fi
# Full mode takes no arguments; an unknown flag must not be read as a request
# to certify the whole corpus.
if [ "$#" -gt 0 ]; then
	echo "check-untested: unknown flag: $1" >&2
	exit 1
fi
CACHE=${GNOPROVE_UNTESTED:-/tmp/gnoprove-untested}
Z3=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin
mkdir -p "$CACHE"
GP=$CACHE/gnoprove
go build -o "$GP" .
# What decides a certificate's premises besides its source.
PROVER=$(cat *.go speclib/*/*.spec oracle/*/*_test.gno | shasum -a 256 | cut -c1-16)

held=0
release() { if [ "$held" = 1 ]; then touch /tmp/prover-free; held=0; fi; }
trap release EXIT
trap 'release; exit 130' INT TERM
acquire() {
	until [ -e /tmp/prover-free ] &&
		[ "$(docker ps --filter name=gnoprove- --format '{{.Names}}' | grep -c .)" = 0 ]; do
		sleep 5
	done
	rm -f /tmp/prover-free
	held=1
}

list=$CACHE/certs.$$
: > "$list"
for c in testdata/certs/*.json $(find corpus -name '*.cert.json' | sort); do
	echo "$c	$c" >> "$list"
done
for f in $(find corpus/gno.land -name '*.gno' | grep -v -e '/whole/' -e 'corpus/gno.land/r/gnoland/blog/blog.gno' -e 'corpus/gno.land/r/gnoland/blog/gnoblog.gno' -e 'corpus/gno.land/r/gnoland/blog/util.gno' -e 'corpus/gno.land/r/gnoland/wugnot/wugnot.gno' -e 'corpus/gno.land/r/gov/dao/dao.gno' -e 'corpus/gno.land/r/gov/dao/types.gno' | sort) examples/*.gno; do
	out=$CACHE/$(basename "$f" .gno)-$(shasum -a 256 < "$f" | cut -c1-16)-$PROVER.json
	if [ ! -s "$out" ]; then
		echo "certifying $f (prover run)"
		acquire
		# -partial: a refused construct is recorded, and its premises still count.
		"$GP" -partial -cert "$out.tmp" -z3 "$Z3" -o "$CACHE/run.vpr" "$f" > "$CACHE/run.log" 2>&1 || true
		release
		[ -s "$out.tmp" ] || { cat "$CACHE/run.log" >&2; echo "$f: no certificate written" >&2; exit 1; }
		mv "$out.tmp" "$out"
	fi
	echo "$f	$out" >> "$list"
done

rc=0
python3 -I - "$list" oracle/ALLOW <<'PY' || rc=$?
import json, sys
listing, allowf = sys.argv[1], sys.argv[2]
allow, bad = {}, 0
for n, line in enumerate(open(allowf), 1):
    line = line.rstrip("\n")
    if not line.strip() or line.startswith("#"):
        continue
    premise, sep, why = line.partition(" -- ")
    if not sep or not premise.strip() or not why.strip():
        print(f"{allowf}:{n}: not `<premise> -- <why>`: {line}")
        bad += 1
        continue
    allow[premise.strip()] = why.strip()
used, allowed, unexplained = set(), 0, 0
for row in open(listing):
    src, path = row.rstrip("\n").split("\t")
    for p in json.load(open(path))["result"]["premises"] or []:
        if p in allow:
            used.add(p)
            allowed += 1
            print(f"{src}: allowlisted: {p}")
        else:
            unexplained += 1
            print(f"UNEXPLAINED {src}: {p}")
for p in sorted(set(allow) - used):
    print(f"{allowf}: stale, no certificate assumes it: {p}")
    bad += 1
print(f"untested premises: {allowed} allowlisted, {unexplained} unexplained")
sys.exit(1 if unexplained or bad else 0)
PY
rm -f "$list"
exit $rc
