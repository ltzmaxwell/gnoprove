#!/bin/sh
# Every premise a certificate leaves untested (result.premises) is either
# tested by an oracle -- and so in premisesTested -- or listed in
# oracle/ALLOW as `<premise> -- <why no VM test can state it>`.
# Certificates: testdata/certs/*.json, the shipped corpus/*.cert.json,
# and one per corpus excerpt and examples file, cached by source and prover
# hash (the prover is slow).
set -eu
cd "$(dirname "$0")"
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
for f in $(find corpus/gno.land -name '*.gno' | grep -v -e 'corpus/gno.land/r/gnoland/blog/blog.gno' -e 'corpus/gno.land/r/gnoland/blog/gnoblog.gno' -e 'corpus/gno.land/r/gnoland/blog/util.gno' -e 'corpus/gno.land/r/gnoland/wugnot/wugnot.gno' -e 'corpus/gno.land/r/gov/dao/dao.gno' -e 'corpus/gno.land/r/gov/dao/types.gno' | sort) examples/*.gno; do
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
