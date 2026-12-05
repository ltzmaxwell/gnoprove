#!/bin/sh
# The module list and the refusal catalogue in docs/language.md are generated:
# re-generate them here and diff against what the reference holds, so neither
# list can drift from the .spec files or the translator.
set -e
cd "$(dirname "$0")/.."
gen=$(mktemp -t specref.XXXXXX)
trap 'rm -f "$gen"' EXIT
sh scripts/gen-specref.sh > "$gen"
python3 - "$gen" docs/language.md <<'PY'
import re, sys

def region(path, name):
    lines = open(path).read().split("\n")
    out, on = [], False
    for l in lines:
        if l.startswith("<!-- BEGIN REF %s" % name):
            on = True
        if on:
            out.append(l)
        if l.startswith("<!-- END REF %s -->" % name):
            return out
    return None

gen, doc = sys.argv[1], sys.argv[2]
bad = 0
for name in ("modules", "refusals"):
    want = region(gen, name)
    have = region(doc, name)
    if want is None:
        print("gen-specref.sh: no %s block" % name)
        bad = 1
        continue
    if have is None:
        print("%s: no generated %s block (markers are missing or unmatched)" % (doc, name))
        bad = 1
        continue
    if want != have:
        print("%s: the %s block is stale; re-run gen-specref.sh" % (doc, name))
        import difflib
        for line in list(difflib.unified_diff(have, want, "%s (document)" % name, "%s (generated)" % name, lineterm=""))[:40]:
            print(line)
        bad = 1
    else:
        print("%s: %s block matches (%d lines)" % (doc, name, len(have)))
sys.exit(1 if bad else 0)
PY
