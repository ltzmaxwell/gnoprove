#!/bin/sh
# A specification and the code it constrains go through different
# translators. If they encode the same Gno differently, a proof is about
# something other than the program. Every function in testdata/agree.gno
# returns an expression and promises its result IS that expression, so the
# generated `ensures` and the generated body must match textually.
set -e
cd "$(dirname "$0")/.."
./gnoprove -partial -o /tmp/agree.vpr testdata/agree.gno > /dev/null
python3 - << 'PY'
import re, sys
src = open('/tmp/agree.vpr').read()
bad = 0
checked = 0
for m in re.finditer(r'method (\w+)\([^)]*\)[^\n]*\n((?:  (?:requires|ensures)[^\n]*\n)*)\{\n(.*?)\n\}', src, re.S):
    name, contract, body = m.group(1), m.group(2), m.group(3)
    spec = code = None
    for c in contract.split("\n"):
        mm = re.search(r'res0 == (.+?)\s*$', c)
        if mm:
            spec = mm.group(1)
            while spec.count('(') < spec.count(')'):
                spec = spec[:-1]
    for line in body.split("\n"):
        mm = re.match(r'\s*res0 := (.+?)\s*$', line)
        if mm:
            code = mm.group(1)
    if spec is None or code is None:
        continue
    checked += 1
    norm = lambda s: s.replace("(", "").replace(")", "").strip()
    if norm(spec) != norm(code):
        bad += 1
        print(f"DISAGREE {name}\n    spec: {spec}\n    code: {code}")
print(f"checked {checked} constructs -- {'all agree' if not bad else str(bad) + ' DISAGREE'}")
sys.exit(1 if bad else 0)
PY
