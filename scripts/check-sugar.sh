#!/bin/sh
# Every `// @ raw` clause across corpus and examples is justified in
# oracle/SUGAR_RAW (zero raw clauses in examples/; pure proof hints in
# corpus/gno.land/p/nt/avl/v0/avl_read.gno are checked to contain no assume or
# inhale). In the original sugared corpus realms and examples/annotated, every
# non-allowlisted clause stays in the sugar.
set -e
cd "$(dirname "$0")/.."
python3 -I - oracle/SUGAR_RAW $(find corpus examples -name '*.gno' | sort) <<'PY'
import re, sys
allowf, files = sys.argv[1], sys.argv[2:]
clause = re.compile(r'^\s*// ?@')
raw = re.compile(r'^\s*// ?@ *raw\b')
raw_proof_hint = re.compile(r'^\s*// ?@ *raw +(assert|fold|unfold|label|memToSkew|heightFits)\b')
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

def check_sugar_style(f):
    # Recursive AVL predicate proofs and out-of-band sidecar/template specs
    # legitimately use acc(Pred, frac), forall, and has(); enforce raw-free on
    # all of them, and sugar-only on the sugared realm corpus & examples/annotated.
    if f.startswith("corpus/gno.land/p/nt/avl/v0/"):
        return False
    if f.startswith("examples/") and not f.startswith("examples/annotated/"):
        return False
    return True

sugar = rawn = unsugared = accn = ownsn = 0
used = set()
for f in files:
    style = check_sugar_style(f)
    for n, line in enumerate(open(f).read().split("\n"), 1):
        if not clause.match(line):
            continue
        at = f"{f}:{n}"
        israw = bool(raw.match(line))
        if israw:
            if f == "corpus/gno.land/p/nt/avl/v0/avl_read.gno" and raw_proof_hint.match(line):
                continue
            if at in allow:
                used.add(at)
                rawn += 1
                continue
            unsugared += 1
            print(f"{at}: raw line not cited: {line.strip()}")
            continue
        if re.search(r'\b(owns|reads)\(', line):
            ownsn += 1
        if not style:
            sugar += 1
            continue
        if re.search(r'\bacc\(', line):
            accn += 1
        if not old.search(line):
            sugar += 1
            continue
        if at in allow:
            used.add(at)
            rawn += 1
            continue
        unsugared += 1
        print(f"{at}: unsugared: {line.strip()}")
for at in sorted(set(allow) - used):
    print(f"{allowf}: stale, the line is in the sugar or gone: {at}")
    bad += 1
if len(allow) > 45:
    print(f"{allowf}: {len(allow)} lines, more than 45"); bad += 1
if accn > 20:
    print(f"acc( outside raw on {accn} lines, more than 20"); bad += 1
if ownsn < 60:
    print(f"owns(/reads( on {ownsn} lines, fewer than 60"); bad += 1
print(f"acc( outside raw: {accn} lines; owns(/reads(: {ownsn} lines")
print(f"clauses: {sugar} in the sugar, {rawn} raw/allowlisted, {unsugared} unsugared")
sys.exit(1 if unsugared or bad else 0)
PY
