#!/bin/sh
# Self-test for check-untested.sh -core: each bad fixture must exit 1 with
# its own message. -mutate removes one check at a time and requires a case
# to catch it.
set -eu
here=$(cd "$(dirname "$0")/.." && pwd)
script=${CORE_SELFTEST_SCRIPT:-$here/scripts/check-untested.sh}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail=0

# make_tree <name>: the script under test and the oracle/ paths it reads.
make_tree() {
	mkdir -p "$tmp/$1/oracle" "$tmp/$1/scripts"
	cp "$script" "$tmp/$1/scripts/check-untested.sh"
	: > "$tmp/$1/oracle/ALLOW"
	: > "$tmp/$1/oracle/CORE-GAPS"
	: > "$tmp/$1/oracle/CORE-PKGS"
}

# cert <path> <source> <hash> <premises> <premisesTested> <verdict> <proved> [pkg] [scope] [args] [summary]
# pkg is the package the certificate names, as a real JSON does; scope is
# "package" or "excerpt", as a real one does; args is its prover.args JSON.
cert() {
	python3 -I - "$@" <<'PY'
import json, sys
args = sys.argv[1:]
path, src, want, prem, ptest, verdict, proved = args[:7]
pkg = args[7] if len(args) > 7 else "oracle"
scope = args[8] if len(args) > 8 else "package"
doc = {"package": {"path": pkg, "source": [src], "srcHash": want, "scope": scope},
       "result": {"verdict": verdict, "premises": json.loads(prem),
                  "premisesTested": json.loads(ptest),
                  "proved": json.loads(proved)}}
if len(args) > 9:
    doc["prover"] = {"args": json.loads(args[9])}
if len(args) > 10:
    doc["result"]["summary"] = args[10]
json.dump(doc, open(path, "w"))
PY
}

hash_of() {
	python3 -I - "$1" <<'PY'
import hashlib, os, sys
data = open(sys.argv[1], "rb").read()
h = hashlib.sha256()
h.update(("%s\n%d\n" % (os.path.basename(sys.argv[1]), len(data))).encode())
h.update(data)
print("sha256:" + h.hexdigest())
PY
}

# dir_prover <path>: stand-in for -recheck that reports SOURCE DIFFERS when
# handed a directory, as the real one does; a file is a clean recheck.
dir_prover() {
	cat > "$1" <<'SH'
#!/bin/sh
for a in "$@"; do last=$a; done
[ -d "$last" ] && { echo "SOURCE DIFFERS: handed a directory: $last"; exit 1; }
exit 0
SH
	chmod +x "$1"
}

# must_fail <case> <message regex> [check-untested args...]
must_fail() {
	n=$1; re=$2; shift 2
	if sh "$tmp/$n/scripts/check-untested.sh" -core "$@" > "$tmp/$n/out" 2>&1; then
		echo "FAIL: $n: -core exited 0"
		fail=1
	elif ! grep -qE -- "$re" "$tmp/$n/out"; then
		echo "FAIL: $n: no /$re/ in the message"
		sed 's/^/  /' "$tmp/$n/out"
		fail=1
	else
		echo "ok: $n exits 1 with /$re/"
	fi
}

# must_pass <case> <message regex> [check-untested args...]
must_pass() {
	n=$1; re=$2; shift 2
	if ! sh "$tmp/$n/scripts/check-untested.sh" -core "$@" > "$tmp/$n/out" 2>&1; then
		echo "FAIL: $n: -core exited 1"
		sed 's/^/  /' "$tmp/$n/out"
		fail=1
	elif ! grep -qE -- "$re" "$tmp/$n/out"; then
		echo "FAIL: $n: no /$re/"
		sed 's/^/  /' "$tmp/$n/out"
		fail=1
	else
		echo "ok: $n passes with /$re/"
	fi
}

# -mutate <check>: replace the check's marked line with a no-op of the same
# indentation (`pass` in Python, `:` in the shell) and require some case to
# fail. Deleting the line would leave an empty if/for body, and every case
# would "catch" the resulting IndentationError instead of the check.
mutate_check() { # <name> <out>
	python3 -I - "$script" "$1" "$2" <<'PYMUT'
import sys
src, name, out = sys.argv[1:4]
mark = "# check:" + name
res, inpy = [], False
for line in open(src):
    if not inpy and "<<'PY'" in line:
        inpy = True
    elif inpy and line.strip() == "PY":
        inpy = False
    if line.rstrip("\n").endswith(mark):
        indent = line[:len(line) - len(line.lstrip())]
        line = indent + ("pass" if inpy else ":") + "\n"
    res.append(line)
open(out, "w").writelines(res)
PYMUT
}

# Compile the mutant's embedded Python before any case runs, so a mutation
# that is a syntax error is reported rather than counted as caught.
python_compiles() { # <script>
	python3 -I - "$1" <<'PYC'
import sys
blocks, cur = [], None
for line in open(sys.argv[1]):
    if cur is None:
        if "<<'PY'" in line:
            cur = []
    elif line.strip() == "PY":
        blocks.append("\n".join(cur))
        cur = None
    else:
        cur.append(line.rstrip("\n"))
for i, b in enumerate(blocks, 1):
    try:
        compile(b, "<block %d>" % i, "exec")
    except SyntaxError as e:
        print("SyntaxError in block %d: %s" % (i, e), file=sys.stderr)
        sys.exit(1)
PYC
}

if [ "${1:-}" = -mutate ]; then
	mut=0
	for name in args package-set src-hash cert-pkg verdict verdict-known \
		proved-empty proved-strings premises-tested premise-bare premise-notnil premise-vm \
		vm-location vm-gaps vm-citation vm-cite core-path recheck recheck-scope \
		recheck-excerpt-arg core-excerpt stale-gap notcert-cert notcert-verdict \
		notcert-summary notcert-hash notcert-refusal; do
		mutate_check "$name" "$tmp/mut-$name.sh"
		if ! python_compiles "$tmp/mut-$name.sh" > "$tmp/mut-$name.err" 2>&1; then
			echo "mutate: $name does not compile"
			sed 's/^/  /' "$tmp/mut-$name.err"
			mut=1
			continue
		fi
		if CORE_SELFTEST_SCRIPT="$tmp/mut-$name.sh" sh "$here/oracle/core-selftest.sh" \
			> "$tmp/mut-$name.out" 2>&1; then
			echo "mutate: $name not caught"
			mut=1
		else
			echo "mutate: $name caught"
		fi
	done
	[ "$mut" = 0 ] || exit 1
	echo "core-selftest: MUTATE PASS"
	exit 0
fi

# 1. CORE with no package lines.
make_tree nocerts
echo '# only comments' > "$tmp/nocerts/oracle/CORE"
must_fail nocerts 'no package lines'

# 2. A package line whose certificate does not exist.
make_tree missing
echo 'oracle/cert.json' > "$tmp/missing/oracle/CORE"
echo 'oracle' > "$tmp/missing/oracle/CORE-PKGS"
must_fail missing 'certificate missing'

# 3. A certificate whose result is null, with its source present.
make_tree nullresult
echo 'package p' > "$tmp/nullresult/oracle/s.gno"
printf '{"package": {"path": "oracle", "source": ["oracle/s.gno"]}, "result": null}\n' \
	> "$tmp/nullresult/oracle/cert.json"
echo 'oracle/cert.json' > "$tmp/nullresult/oracle/CORE"
echo 'oracle' > "$tmp/nullresult/oracle/CORE-PKGS"
must_fail nullresult 'result is null'

# 4. A certificate whose recorded source hash does not match its source.
make_tree stale
echo 'package p' > "$tmp/stale/oracle/s.gno"
cert "$tmp/stale/oracle/cert.json" oracle/s.gno sha256:0000 '[]' '[]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/stale/oracle/CORE"
echo 'oracle' > "$tmp/stale/oracle/CORE-PKGS"
must_fail stale 'srcHash'

# 5. A good tree: one matching certificate, no premises.
make_tree good
echo 'package p' > "$tmp/good/oracle/s.gno"
cert "$tmp/good/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/good" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/good/oracle/CORE"
echo 'oracle' > "$tmp/good/oracle/CORE-PKGS"
must_pass good '^core: 0 tested, 0 allow-vm, 0 allow, 0 untested, 0 not certified$'
must_pass good '^ratchet: 0 gaps left$'

# 6. A vm: reason outside the oracle/ and the gno checkout is still untested,
# so its premise is a new gap: the gnoroot check is the only reason it fails.
make_tree vmpath
echo 'package p' > "$tmp/vmpath/oracle/s.gno"
printf 'package fix\n' > "$tmp/vmpath/fix_filetest.gno"
cert "$tmp/vmpath/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/vmpath" && hash_of oracle/s.gno)" '["P"]' '[]' PARTIAL '["F"]'
printf 'P -- checked on the VM at vm: %s/fix_filetest.gno\n' "$tmp/vmpath" \
	> "$tmp/vmpath/oracle/ALLOW"
echo 'oracle/cert.json' > "$tmp/vmpath/oracle/CORE"
echo 'oracle' > "$tmp/vmpath/oracle/CORE-PKGS"
must_fail vmpath '^NEW gap: untested P$'

# 7. A vm: path under the tree's oracle/ counts as tested, so it is no gap.
make_tree vmtest
echo 'package p' > "$tmp/vmtest/oracle/s.gno"
printf 'package fix\n' > "$tmp/vmtest/oracle/fix_filetest.gno"
cert "$tmp/vmtest/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/vmtest" && hash_of oracle/s.gno)" '["P"]' '[]' PARTIAL '["F"]'
printf 'P -- checked on the VM at vm: %s/oracle/fix_filetest.gno\n' "$tmp/vmtest" \
	> "$tmp/vmtest/oracle/ALLOW"
echo 'oracle/cert.json' > "$tmp/vmtest/oracle/CORE"
echo 'oracle' > "$tmp/vmtest/oracle/CORE-PKGS"
must_pass vmtest '^core: 0 tested, 1 allow-vm, 0 allow, 0 untested, 0 not certified$'

# 8. A cert line commented out: its package leaves the set, so CORE-PKGS
# catches it even though one other cert line still names a package.
make_tree commented
mkdir -p "$tmp/commented/corpus/gno.land/p/nt/aaa/v0"
echo 'package p' > "$tmp/commented/oracle/s.gno"
cert "$tmp/commented/corpus/gno.land/p/nt/aaa/v0/aaa.cert.json" oracle/s.gno \
	"$(cd "$tmp/commented" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' gno.land/p/nt/aaa/v0
printf '%s\n' corpus/gno.land/p/nt/aaa/v0/aaa.cert.json \
	'#corpus/gno.land/p/nt/bbb/v0/bbb.cert.json' > "$tmp/commented/oracle/CORE"
printf '%s\n' gno.land/p/nt/aaa/v0 gno.land/p/nt/bbb/v0 \
	> "$tmp/commented/oracle/CORE-PKGS"
must_fail commented 'CORE-PKGS'

# 9. A cert line turned into `# not certified`: the package is still named,
# so the set holds and the new gap is what the ratchet reports.
make_tree notcertified
mkdir -p "$tmp/notcertified/corpus/gno.land/p/nt/aaa/v0"
echo 'package p' > "$tmp/notcertified/oracle/s.gno"
cert "$tmp/notcertified/corpus/gno.land/p/nt/aaa/v0/aaa.cert.json" oracle/s.gno \
	"$(cd "$tmp/notcertified" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' gno.land/p/nt/aaa/v0
printf '%s\n' corpus/gno.land/p/nt/aaa/v0/aaa.cert.json \
	'# not certified: gno.land/p/nt/bbb/v0 — corpus/gno.land/p/nt/bbb/v0/bbb.gno:3: the tool now refuses it' \
	> "$tmp/notcertified/oracle/CORE"
mkdir -p "$tmp/notcertified/corpus/gno.land/p/nt/bbb/v0"
printf 'package p\n\nfunc F() {}\n' > "$tmp/notcertified/corpus/gno.land/p/nt/bbb/v0/bbb.gno"
printf '%s\n' gno.land/p/nt/aaa/v0 gno.land/p/nt/bbb/v0 \
	> "$tmp/notcertified/oracle/CORE-PKGS"
must_fail notcertified 'NEW gap: not certified: gno.land/p/nt/bbb/v0'

# 10. An extra package line, as appending blog's cert to CORE would be.
make_tree extra
mkdir -p "$tmp/extra/corpus/gno.land/p/nt/aaa/v0"
echo 'package p' > "$tmp/extra/oracle/s.gno"
cert "$tmp/extra/corpus/gno.land/p/nt/aaa/v0/aaa.cert.json" oracle/s.gno \
	"$(cd "$tmp/extra" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' gno.land/p/nt/aaa/v0
printf '%s\n' corpus/gno.land/p/nt/aaa/v0/aaa.cert.json \
	corpus/gno.land/p/nt/bbb/v0/bbb.cert.json > "$tmp/extra/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/extra/oracle/CORE-PKGS"
must_fail extra 'CORE-PKGS'

# 11. A fabricated premisesTested path names no oracle test.
make_tree fabpt
echo 'package p' > "$tmp/fabpt/oracle/s.gno"
cert "$tmp/fabpt/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/fabpt" && hash_of oracle/s.gno)" '[]' \
	'["oracle/nope_filetest.gno"]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/fabpt/oracle/CORE"
echo 'oracle' > "$tmp/fabpt/oracle/CORE-PKGS"
must_fail fabpt 'premisesTested names no existing test file'

# 12. A bare premisesTested name that no oracle test function or clause names.
make_tree premise-bare
echo 'package p' > "$tmp/premise-bare/oracle/s.gno"
cert "$tmp/premise-bare/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/premise-bare" && hash_of oracle/s.gno)" '[]' \
	'["zz_fabricated_GetCoin"]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/premise-bare/oracle/CORE"
echo 'oracle' > "$tmp/premise-bare/oracle/CORE-PKGS"
must_fail premise-bare 'premisesTested names no oracle test function or quoted clause'

# 13. A bare name the oracles really name (a test function and a quoted
# clause) counts as tested.
make_tree premise-ok
mkdir -p "$tmp/premise-ok/oracle/mod"
printf 'package mod\n\nfunc TestThing(t *testing.T) {}\n\n// assume pure func (r realm) IsCode() bool\n' \
	> "$tmp/premise-ok/oracle/mod/mod_test.gno"
echo 'package p' > "$tmp/premise-ok/oracle/s.gno"
cert "$tmp/premise-ok/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/premise-ok" && hash_of oracle/s.gno)" '[]' \
	'["TestThing", "gno0p9_realm_IsCode"]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/premise-ok/oracle/CORE"
echo 'oracle' > "$tmp/premise-ok/oracle/CORE-PKGS"
must_pass premise-ok '^core: 2 tested, 0 allow-vm, 0 allow, 0 untested, 0 not certified$'

# 13b. The errors.New not-nil premise the certificate marks tested passes
# when an oracle quotes the clause above the if that exercises it.
make_tree premise-notnil-ok
mkdir -p "$tmp/premise-notnil-ok/oracle/errors_new"
printf 'package errors_new\n\nimport "testing"\n\nfunc TestThing(t *testing.T) {\n\t// assume func errors.New(text string) error\n\t//   ensures result != nil\n\tif errors.New("x") == nil {\n\t\tt.Errorf("nil")\n\t}\n}\n' \
	> "$tmp/premise-notnil-ok/oracle/errors_new/errors_new_test.gno"
echo 'package p' > "$tmp/premise-notnil-ok/oracle/s.gno"
cert "$tmp/premise-notnil-ok/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/premise-notnil-ok" && hash_of oracle/s.gno)" '[]' \
	'["ErrX is not nil (errors.New never returns it)"]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/premise-notnil-ok/oracle/CORE"
echo 'oracle' > "$tmp/premise-notnil-ok/oracle/CORE-PKGS"
must_pass premise-notnil-ok '^core: 1 tested, 0 allow-vm, 0 allow, 0 untested, 0 not certified$'

# 13c. The same entry dies with the premise-bare message when the oracle
# copy quotes some other clause instead.
make_tree premise-notnil-noclause
mkdir -p "$tmp/premise-notnil-noclause/oracle/mod"
printf 'package mod\n\n// assume pure func (r realm) IsCode() bool\n' \
	> "$tmp/premise-notnil-noclause/oracle/mod/mod_test.gno"
echo 'package p' > "$tmp/premise-notnil-noclause/oracle/s.gno"
cert "$tmp/premise-notnil-noclause/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/premise-notnil-noclause" && hash_of oracle/s.gno)" '[]' \
	'["ErrX is not nil (errors.New never returns it)"]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/premise-notnil-noclause/oracle/CORE"
echo 'oracle' > "$tmp/premise-notnil-noclause/oracle/CORE-PKGS"
must_fail premise-notnil-noclause 'premisesTested names no oracle test function or quoted clause'

# 14. A vm: premisesTested path outside the oracle/ and the gno checkout.
make_tree premise-vm-outside
echo 'package p' > "$tmp/premise-vm-outside/oracle/s.gno"
printf 'package fix\n' > "$tmp/premise-vm-outside/fix_filetest.gno"
cert "$tmp/premise-vm-outside/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/premise-vm-outside" && hash_of oracle/s.gno)" '[]' \
	'["vm:'"$tmp"'/premise-vm-outside/fix_filetest.gno"]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/premise-vm-outside/oracle/CORE"
echo 'oracle' > "$tmp/premise-vm-outside/oracle/CORE-PKGS"
must_fail premise-vm-outside 'premisesTested vm: path is not an existing'

# 15. Another package's certificate standing in for a pinned one.
make_tree cert-elsewhere
mkdir -p "$tmp/cert-elsewhere/corpus/gno.land/p/nt/addrset/v0"
echo 'package p' > "$tmp/cert-elsewhere/oracle/s.gno"
cert "$tmp/cert-elsewhere/corpus/gno.land/p/nt/addrset/v0/x.cert.json" oracle/s.gno \
	"$(cd "$tmp/cert-elsewhere" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' \
	gno.land/r/gnoland/blog
echo 'corpus/gno.land/p/nt/addrset/v0/x.cert.json' > "$tmp/cert-elsewhere/oracle/CORE"
echo 'gno.land/p/nt/addrset/v0' > "$tmp/cert-elsewhere/oracle/CORE-PKGS"
must_fail cert-elsewhere 'certificate names package gno.land/r/gnoland/blog'

# 16. A certificate the prover no longer reproduces (-recheck).
make_tree recheck
echo 'package p' > "$tmp/recheck/oracle/s.gno"
cert "$tmp/recheck/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/recheck" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/recheck/oracle/CORE"
echo 'oracle' > "$tmp/recheck/oracle/CORE-PKGS"
printf '#!/bin/sh\necho "RESULT DIFFERS"\nexit 1\n' > "$tmp/recheck/gnoprove"
chmod +x "$tmp/recheck/gnoprove"
GNOPROVE_CORE_PROVER="$tmp/recheck/gnoprove" must_fail recheck 'recheck differs' -recheck

# 16b. A package-scope cert rechecks its directory, so an extra .gno file it
# never claimed is SOURCE DIFFERS rather than a recheck that passes.
make_tree recheck-pkg-extra-file
echo 'package p' > "$tmp/recheck-pkg-extra-file/oracle/s.gno"
cert "$tmp/recheck-pkg-extra-file/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/recheck-pkg-extra-file" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' oracle package
echo 'package q' > "$tmp/recheck-pkg-extra-file/oracle/extra.gno"
echo 'oracle/cert.json' > "$tmp/recheck-pkg-extra-file/oracle/CORE"
echo 'oracle' > "$tmp/recheck-pkg-extra-file/oracle/CORE-PKGS"
dir_prover "$tmp/recheck-pkg-extra-file/gnoprove"
export GNOPROVE_CORE_PROVER="$tmp/recheck-pkg-extra-file/gnoprove"
must_fail recheck-pkg-extra-file 'SOURCE DIFFERS|-recheck differs' -recheck-one oracle/cert.json
unset GNOPROVE_CORE_PROVER

# 16c. An excerpt rechecks the single file it names; a sibling .gno file in
# its directory is not one it claimed and must not be hashed. The CORE line is
# a package-scope cert, since -core rejects an excerpt in CORE.
make_tree recheck-excerpt-file
echo 'package p' > "$tmp/recheck-excerpt-file/oracle/s.gno"
cert "$tmp/recheck-excerpt-file/oracle/pkg.cert.json" oracle/s.gno \
	"$(cd "$tmp/recheck-excerpt-file" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' \
	oracle package
cert "$tmp/recheck-excerpt-file/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/recheck-excerpt-file" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' \
	oracle excerpt '["-excerpt=true"]'
echo 'package q' > "$tmp/recheck-excerpt-file/oracle/extra.gno"
echo 'oracle/pkg.cert.json' > "$tmp/recheck-excerpt-file/oracle/CORE"
echo 'oracle' > "$tmp/recheck-excerpt-file/oracle/CORE-PKGS"
dir_prover "$tmp/recheck-excerpt-file/gnoprove"
export GNOPROVE_CORE_PROVER="$tmp/recheck-excerpt-file/gnoprove"
must_pass recheck-excerpt-file 'core: rechecked 1 of 1 certificates' -recheck-one oracle/cert.json
unset GNOPROVE_CORE_PROVER

# 16d. A cert whose scope says excerpt but whose prover.args never asked for
# -excerpt must not recheck: the scope and the args disagree.
make_tree recheck-scope-args
echo 'package p' > "$tmp/recheck-scope-args/oracle/s.gno"
echo 'package q' > "$tmp/recheck-scope-args/oracle/zz_extra.gno"
cert "$tmp/recheck-scope-args/oracle/pkg.cert.json" oracle/s.gno \
	"$(cd "$tmp/recheck-scope-args" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' oracle package
cert "$tmp/recheck-scope-args/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/recheck-scope-args" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' oracle excerpt
echo 'oracle/pkg.cert.json' > "$tmp/recheck-scope-args/oracle/CORE"
echo 'oracle' > "$tmp/recheck-scope-args/oracle/CORE-PKGS"
dir_prover "$tmp/recheck-scope-args/gnoprove"
export GNOPROVE_CORE_PROVER="$tmp/recheck-scope-args/gnoprove"
must_fail recheck-scope-args 'scope/args mismatch' -recheck-one oracle/cert.json
unset GNOPROVE_CORE_PROVER

# 17. A FAILED verdict proves nothing.
make_tree failed
echo 'package p' > "$tmp/failed/oracle/s.gno"
cert "$tmp/failed/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/failed" && hash_of oracle/s.gno)" '[]' '[]' FAILED '["F"]'
echo 'oracle/cert.json' > "$tmp/failed/oracle/CORE"
echo 'oracle' > "$tmp/failed/oracle/CORE-PKGS"
must_fail failed 'result.verdict is FAILED'

# 18. A verdict gnoprove never emits for a proving certificate.
make_tree verdict-unknown
echo 'package p' > "$tmp/verdict-unknown/oracle/s.gno"
cert "$tmp/verdict-unknown/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/verdict-unknown" && hash_of oracle/s.gno)" '[]' '[]' ERROR '["F"]'
echo 'oracle/cert.json' > "$tmp/verdict-unknown/oracle/CORE"
echo 'oracle' > "$tmp/verdict-unknown/oracle/CORE-PKGS"
must_fail verdict-unknown 'not one of PROVED or PARTIAL'

# 19. An empty proved list proves nothing.
make_tree empty
echo 'package p' > "$tmp/empty/oracle/s.gno"
cert "$tmp/empty/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/empty" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '[]'
echo 'oracle/cert.json' > "$tmp/empty/oracle/CORE"
echo 'oracle' > "$tmp/empty/oracle/CORE-PKGS"
must_fail empty 'result.proved is empty'

# 20. A proved list holding an empty name proves nothing.
make_tree proved-string
echo 'package p' > "$tmp/proved-string/oracle/s.gno"
cert "$tmp/proved-string/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/proved-string" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '[""]'
echo 'oracle/cert.json' > "$tmp/proved-string/oracle/CORE"
echo 'oracle' > "$tmp/proved-string/oracle/CORE-PKGS"
must_fail proved-string 'empty or non-string entry'

# 21. An allow line in CORE-GAPS without a vm: citation.
make_tree novm
echo 'package p' > "$tmp/novm/oracle/s.gno"
cert "$tmp/novm/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/novm" && hash_of oracle/s.gno)" '["P"]' '[]' PARTIAL '["F"]'
printf 'P -- a reason with no VM test\n' > "$tmp/novm/oracle/ALLOW"
echo 'allow P' > "$tmp/novm/oracle/CORE-GAPS"
echo 'oracle/cert.json' > "$tmp/novm/oracle/CORE"
echo 'oracle' > "$tmp/novm/oracle/CORE-PKGS"
must_fail novm 'has no vm: citation'

# 22. An allow line whose vm: citation is empty.
make_tree vm-empty
echo 'package p' > "$tmp/vm-empty/oracle/s.gno"
cert "$tmp/vm-empty/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/vm-empty" && hash_of oracle/s.gno)" '["P"]' '[]' PARTIAL '["F"]'
printf 'P -- a reason\n' > "$tmp/vm-empty/oracle/ALLOW"
printf 'allow P vm: \n' > "$tmp/vm-empty/oracle/CORE-GAPS"
echo 'oracle/cert.json' > "$tmp/vm-empty/oracle/CORE"
echo 'oracle' > "$tmp/vm-empty/oracle/CORE-PKGS"
must_fail vm-empty 'has an empty vm: citation'

# 23. A whole/ cert path maps to its package, not the file or the whole dir.
make_tree whole
mkdir -p "$tmp/whole/corpus/gno.land/p/nt/avl/v0/whole"
echo 'package p' > "$tmp/whole/oracle/s.gno"
cert "$tmp/whole/corpus/gno.land/p/nt/avl/v0/whole/avl.cert.json" oracle/s.gno \
	"$(cd "$tmp/whole" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' gno.land/p/nt/avl/v0
echo 'corpus/gno.land/p/nt/avl/v0/whole/avl.cert.json' > "$tmp/whole/oracle/CORE"
echo 'gno.land/p/nt/avl/v0' > "$tmp/whole/oracle/CORE-PKGS"
must_pass whole '^core: 0 tested, 0 allow-vm, 0 allow, 0 untested, 0 not certified$'

# 24. An unknown -core flag dies instead of silently skipping the recheck.
make_tree badflag
echo 'package p' > "$tmp/badflag/oracle/s.gno"
cert "$tmp/badflag/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/badflag" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]'
echo 'oracle/cert.json' > "$tmp/badflag/oracle/CORE"
echo 'oracle' > "$tmp/badflag/oracle/CORE-PKGS"
must_fail badflag 'unknown -core flag' -rechek

# 26. A CORE path containing `..` is rejected before it is trusted.
make_tree core-path
echo 'package p' > "$tmp/core-path/oracle/s.gno"
cert "$tmp/core-path/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/core-path" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]'
printf '%s\n' 'corpus/../x.cert.json' > "$tmp/core-path/oracle/CORE"
echo 'oracle' > "$tmp/core-path/oracle/CORE-PKGS"
must_fail core-path 'may not contain'

# 27. A CORE-GAPS vm: citation that is neither `none — <why>` nor a test path.
make_tree vm-cite
echo 'package p' > "$tmp/vm-cite/oracle/s.gno"
cert "$tmp/vm-cite/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/vm-cite" && hash_of oracle/s.gno)" '["P"]' '[]' PARTIAL '["F"]'
printf 'P -- a reason\n' > "$tmp/vm-cite/oracle/ALLOW"
printf 'allow P vm: x\n' > "$tmp/vm-cite/oracle/CORE-GAPS"
echo 'oracle/cert.json' > "$tmp/vm-cite/oracle/CORE"
echo 'oracle' > "$tmp/vm-cite/oracle/CORE-PKGS"
must_fail vm-cite 'cites vm: x'

# 28. The same with an existing path outside the oracle/ and the gno checkout.
make_tree vm-cite-outside
echo 'package p' > "$tmp/vm-cite-outside/oracle/s.gno"
cert "$tmp/vm-cite-outside/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/vm-cite-outside" && hash_of oracle/s.gno)" '["P"]' '[]' PARTIAL '["F"]'
printf 'P -- a reason\n' > "$tmp/vm-cite-outside/oracle/ALLOW"
printf 'allow P vm: /etc/hosts\n' > "$tmp/vm-cite-outside/oracle/CORE-GAPS"
echo 'oracle/cert.json' > "$tmp/vm-cite-outside/oracle/CORE"
echo 'oracle' > "$tmp/vm-cite-outside/oracle/CORE-PKGS"
must_fail vm-cite-outside 'cites vm: /etc/hosts'

# 29. A CORE certificate whose scope is excerpt proves one file, not a package.
make_tree core-excerpt-cert
echo 'package p' > "$tmp/core-excerpt-cert/oracle/s.gno"
cert "$tmp/core-excerpt-cert/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/core-excerpt-cert" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]' \
	oracle excerpt '["-excerpt=true"]'
echo 'oracle/cert.json' > "$tmp/core-excerpt-cert/oracle/CORE"
echo 'oracle' > "$tmp/core-excerpt-cert/oracle/CORE-PKGS"
must_fail core-excerpt-cert 'proves a whole package, not an excerpt'

# 30. A CORE-GAPS allow/untested line that no CORE certificate produces.
make_tree stale-gap
echo 'package p' > "$tmp/stale-gap/oracle/s.gno"
cert "$tmp/stale-gap/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/stale-gap" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]'
printf 'P -- a reason\n' > "$tmp/stale-gap/oracle/ALLOW"
printf '%s\n' 'allow P vm: none — no test can state it' > "$tmp/stale-gap/oracle/CORE-GAPS"
echo 'oracle/cert.json' > "$tmp/stale-gap/oracle/CORE"
echo 'oracle' > "$tmp/stale-gap/oracle/CORE-PKGS"
must_fail stale-gap 'no CORE certificate produces'

# 31. A `not certified:` line for a package that CORE does not list.
make_tree stale-notcert
echo 'package p' > "$tmp/stale-notcert/oracle/s.gno"
cert "$tmp/stale-notcert/oracle/cert.json" oracle/s.gno \
	"$(cd "$tmp/stale-notcert" && hash_of oracle/s.gno)" '[]' '[]' PARTIAL '["F"]'
printf '%s\n' 'not certified: oracle — gnoprove: a stale message' > "$tmp/stale-notcert/oracle/CORE-GAPS"
echo 'oracle/cert.json' > "$tmp/stale-notcert/oracle/CORE"
echo 'oracle' > "$tmp/stale-notcert/oracle/CORE-PKGS"
must_fail stale-notcert 'is a gap no CORE certificate produces'

# 32. A FAILED `not certified:` line with no package-scope corpus certificate.
make_tree notcert-cert
sum='the backend did not verify this file; vacuity PASS/PASS'
printf '%s\n' "# not certified: gno.land/p/nt/aaa/v0 — FAILED: $sum" > "$tmp/notcert-cert/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-cert/oracle/CORE-PKGS"
must_fail notcert-cert '0 package-scope corpus certificates'

# 33. The certificate the FAILED line names did not fail.
make_tree notcert-verdict
mkdir -p "$tmp/notcert-verdict/corpus/gno.land/p/nt/aaa/v0/whole"
printf 'package p\n' > "$tmp/notcert-verdict/corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno"
cert "$tmp/notcert-verdict/corpus/gno.land/p/nt/aaa/v0/whole/aaa.cert.json" \
	corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno \
	"$(cd "$tmp/notcert-verdict" && hash_of corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno)" \
	'[]' '[]' PARTIAL '["F"]' gno.land/p/nt/aaa/v0 package '[]' "$sum"
printf '%s\n' "# not certified: gno.land/p/nt/aaa/v0 — FAILED: $sum" > "$tmp/notcert-verdict/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-verdict/oracle/CORE-PKGS"
must_fail notcert-verdict 'result.verdict is'

# 34. The certificate's summary is not the one the FAILED line reports.
make_tree notcert-summary
mkdir -p "$tmp/notcert-summary/corpus/gno.land/p/nt/aaa/v0/whole"
printf 'package p\n' > "$tmp/notcert-summary/corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno"
cert "$tmp/notcert-summary/corpus/gno.land/p/nt/aaa/v0/whole/aaa.cert.json" \
	corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno \
	"$(cd "$tmp/notcert-summary" && hash_of corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno)" \
	'[]' '[]' FAILED '["F"]' gno.land/p/nt/aaa/v0 package '[]' \
	'the backend did not verify this file; vacuity PASS/NOT-CHECKED'
printf '%s\n' "# not certified: gno.land/p/nt/aaa/v0 — FAILED: $sum" > "$tmp/notcert-summary/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-summary/oracle/CORE-PKGS"
must_fail notcert-summary 'result.summary'

# 35. A `; vacuity …` tail dropped from the FAILED line is a stale summary.
make_tree notcert-summary-drop
mkdir -p "$tmp/notcert-summary-drop/corpus/gno.land/p/nt/aaa/v0/whole"
printf 'package p\n' > "$tmp/notcert-summary-drop/corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno"
cert "$tmp/notcert-summary-drop/corpus/gno.land/p/nt/aaa/v0/whole/aaa.cert.json" \
	corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno \
	"$(cd "$tmp/notcert-summary-drop" && hash_of corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno)" \
	'[]' '[]' FAILED '["F"]' gno.land/p/nt/aaa/v0 package '[]' \
	'the backend did not verify this file; vacuity PASS/NOT-CHECKED'
printf '%s\n' '# not certified: gno.land/p/nt/aaa/v0 — FAILED: the backend did not verify this file' \
	> "$tmp/notcert-summary-drop/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-summary-drop/oracle/CORE-PKGS"
must_fail notcert-summary-drop 'result.summary'

# 36. The certificate's source does not hash to the stored srcHash.
make_tree notcert-hash
mkdir -p "$tmp/notcert-hash/corpus/gno.land/p/nt/aaa/v0/whole"
printf 'package p\n' > "$tmp/notcert-hash/corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno"
cert "$tmp/notcert-hash/corpus/gno.land/p/nt/aaa/v0/whole/aaa.cert.json" \
	corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno \
	sha256:stale '[]' '[]' FAILED '["F"]' gno.land/p/nt/aaa/v0 package '[]' "$sum"
printf '%s\n' "# not certified: gno.land/p/nt/aaa/v0 — FAILED: $sum" > "$tmp/notcert-hash/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-hash/oracle/CORE-PKGS"
must_fail notcert-hash 'srcHash'

# 37. A refusal that does not quote a real corpus file at a real line.
make_tree notcert-refusal
printf '%s\n' '# not certified: gno.land/p/nt/aaa/v0 — the tool refuses it' > "$tmp/notcert-refusal/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-refusal/oracle/CORE-PKGS"
must_fail notcert-refusal 'neither a FAILED message nor a'

# 38. The certificate whose path matches names a different package.
make_tree notcert-cert-pkg
mkdir -p "$tmp/notcert-cert-pkg/corpus/gno.land/p/nt/aaa/v0/whole"
printf 'package p\n' > "$tmp/notcert-cert-pkg/corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno"
cert "$tmp/notcert-cert-pkg/corpus/gno.land/p/nt/aaa/v0/whole/aaa.cert.json" \
	corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno \
	"$(cd "$tmp/notcert-cert-pkg" && hash_of corpus/gno.land/p/nt/aaa/v0/whole/aaa.gno)" \
	'[]' '[]' FAILED '["F"]' gno.land/p/nt/bbb/v0 package '[]' "$sum"
printf '%s\n' "# not certified: gno.land/p/nt/aaa/v0 — FAILED: $sum" > "$tmp/notcert-cert-pkg/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-cert-pkg/oracle/CORE-PKGS"
must_fail notcert-cert-pkg 'names package'

# 39. The certificate lists no source, so its hash is the hash of nothing.
make_tree notcert-source-empty
mkdir -p "$tmp/notcert-source-empty/corpus/gno.land/p/nt/aaa/v0/whole"
python3 -I - "$tmp/notcert-source-empty/corpus/gno.land/p/nt/aaa/v0/whole/aaa.cert.json" "$sum" <<'PY'
import hashlib, json, sys
doc = {"package": {"path": "gno.land/p/nt/aaa/v0", "source": [],
                   "srcHash": "sha256:" + hashlib.sha256().hexdigest(),
                   "scope": "package"},
       "result": {"verdict": "FAILED", "premises": [], "premisesTested": [],
                  "proved": ["F"], "summary": sys.argv[2]}}
json.dump(doc, open(sys.argv[1], "w"))
PY
printf '%s\n' "# not certified: gno.land/p/nt/aaa/v0 — FAILED: $sum" > "$tmp/notcert-source-empty/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-source-empty/oracle/CORE-PKGS"
must_fail notcert-source-empty 'package.source is empty'

# 40. The certificate names a source file that does not exist.
make_tree notcert-source-missing
mkdir -p "$tmp/notcert-source-missing/corpus/gno.land/p/nt/aaa/v0/whole"
cert "$tmp/notcert-source-missing/corpus/gno.land/p/nt/aaa/v0/whole/aaa.cert.json" \
	corpus/gno.land/p/nt/aaa/v0/whole/gone.gno \
	sha256:stale '[]' '[]' FAILED '["F"]' gno.land/p/nt/aaa/v0 package '[]' "$sum"
printf '%s\n' "# not certified: gno.land/p/nt/aaa/v0 — FAILED: $sum" > "$tmp/notcert-source-missing/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-source-missing/oracle/CORE-PKGS"
must_fail notcert-source-missing 'package.source file is missing'

# 41. A refusal quotes another package's file, not one under its own dir.
make_tree notcert-refusal-other
mkdir -p "$tmp/notcert-refusal-other/corpus/gno.land/p/nt/aaa/v0" \
	"$tmp/notcert-refusal-other/corpus/gno.land/p/nt/bbb/v0"
printf 'package p\n' > "$tmp/notcert-refusal-other/corpus/gno.land/p/nt/bbb/v0/bbb.gno"
printf '%s\n' '# not certified: gno.land/p/nt/aaa/v0 — corpus/gno.land/p/nt/bbb/v0/bbb.gno:1: x' \
	> "$tmp/notcert-refusal-other/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-refusal-other/oracle/CORE-PKGS"
must_fail notcert-refusal-other 'neither a FAILED message nor a'

# 42. A refusal quotes a line past the end of the file it names.
make_tree notcert-line-range
mkdir -p "$tmp/notcert-line-range/corpus/gno.land/p/nt/aaa/v0"
printf 'package p\n' > "$tmp/notcert-line-range/corpus/gno.land/p/nt/aaa/v0/aaa.gno"
printf '%s\n' '# not certified: gno.land/p/nt/aaa/v0 — corpus/gno.land/p/nt/aaa/v0/aaa.gno:99: x' \
	> "$tmp/notcert-line-range/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-line-range/oracle/CORE-PKGS"
must_fail notcert-line-range 'neither a FAILED message nor a'

# 43. A refusal quotes a path that climbs into another package with `..`.
make_tree notcert-refusal-dotdot
mkdir -p "$tmp/notcert-refusal-dotdot/corpus/gno.land/p/nt/aaa/v0" \
	"$tmp/notcert-refusal-dotdot/corpus/gno.land/p/nt/bbb/v0"
printf 'package p\n' > "$tmp/notcert-refusal-dotdot/corpus/gno.land/p/nt/bbb/v0/bbb.gno"
printf '%s\n' '# not certified: gno.land/p/nt/aaa/v0 — corpus/gno.land/p/nt/aaa/v0/../../bbb/v0/bbb.gno:1: x' \
	> "$tmp/notcert-refusal-dotdot/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-refusal-dotdot/oracle/CORE-PKGS"
must_fail notcert-refusal-dotdot 'neither a FAILED message nor a'

# 44. A refusal quotes a path that climbs out of corpus/ entirely with `..`.
make_tree notcert-refusal-escape
mkdir -p "$tmp/notcert-refusal-escape/corpus/gno.land/p/nt/aaa/v0" \
	"$tmp/notcert-refusal-escape/outside"
printf 'package p\n' > "$tmp/notcert-refusal-escape/corpus/gno.land/p/nt/aaa/v0/aaa.gno"
printf 'package p\n' > "$tmp/notcert-refusal-escape/outside/x.gno"
printf '%s\n' '# not certified: gno.land/p/nt/aaa/v0 — corpus/gno.land/p/nt/aaa/v0/../../../../../../outside/x.gno:1: x' \
	> "$tmp/notcert-refusal-escape/oracle/CORE"
echo 'gno.land/p/nt/aaa/v0' > "$tmp/notcert-refusal-escape/oracle/CORE-PKGS"
must_fail notcert-refusal-escape 'neither a FAILED message nor a'

[ "$fail" = 0 ] || exit 1
echo "core-selftest: PASS"
