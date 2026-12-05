#!/bin/sh
# Every `// @` clause of corpus and examples is in the sugar:
# no acc(, accAll(, forall, resN or model word (obj has bal sum) outside a
# line oracle/SUGAR_RAW cites; every raw line there is cited too.
set -e
cd "$(dirname "$0")/.."
python3 -I - oracle/SUGAR_RAW $(find corpus examples -name '*.gno' | sort) <<'PY'
import re, sys
allowf, files = sys.argv[1], sys.argv[2:]
clause = re.compile(r'^\s*// ?@')
raw = re.compile(r'^\s*// ?@ *raw\b')
old = re.compile(r'\bacc(All)?\(|\bforall |(?<![\w.])res[0-9]+\b|(?<![\w.])(obj|has|bal|sum)\(')
allow, bad = {}, 0
for n, line in enumerate(open(allowf), 1):
    line = line.rstrip("\n")
    if not line.strip() or line.startswith("#"):
        continue
    at, sep, why = line.partition(" -- ")
    if not sep or not re.match(r'^\S+:\d+$', at.strip()) or not why.strip():
        print(f"{allowf}:{n}: not `<file>:<line> -- <why>`: {line}")
        bad += 1
        continue
    allow[at.strip()] = why.strip()
sugar = rawn = unsugared = accn = ownsn = 0
used = set()
for f in files:
    for n, line in enumerate(open(f).read().split("\n"), 1):
        if not clause.match(line):
            continue
        at = f"{f}:{n}"
        israw = bool(raw.match(line))
        if not israw and re.search(r'\bacc\(', line):
            accn += 1
        if re.search(r'\b(owns|reads)\(', line):
            ownsn += 1
        if not israw and not old.search(line):
            sugar += 1
            continue
        if at in allow:
            used.add(at)
            rawn += 1
            continue
        unsugared += 1
        what = "raw line not cited" if israw else "unsugared"
        print(f"{at}: {what}: {line.strip()}")
for at in sorted(set(allow) - used):
    print(f"{allowf}: stale, the line is in the sugar or gone: {at}")
    bad += 1
if len(allow) > 40:
    print(f"{allowf}: {len(allow)} lines, more than 40"); bad += 1
if accn > 20:
    print(f"acc( outside raw on {accn} lines, more than 20"); bad += 1
if ownsn < 60:
    print(f"owns(/reads( on {ownsn} lines, fewer than 60"); bad += 1
print(f"acc( outside raw: {accn} lines; owns(/reads(: {ownsn} lines")
print(f"clauses: {sugar} in the sugar, {rawn} raw (allowlisted), {unsugared} unsugared")
sys.exit(1 if unsugared or bad else 0)
PY
