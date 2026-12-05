#!/bin/sh
# corpus/VERDICTS (index) plus a per-file `.verdict` sidecar beside every
# landed filetest and txtar, all regenerated from oracle/FILETESTS.
# `-write` bootstraps; the default mode regenerates and compares, so drift
# (or a missing/extra sidecar) fails CI.
set -e
cd "$(dirname "$0")/.."
mode=${1:-check}
case "$mode" in check|-write|write) ;; *) echo "usage: sh scripts/check-verdicts.sh [check|-write]" >&2; exit 2 ;; esac
python3 - "$mode" << 'PY'
import glob, os, sys

mode = sys.argv[1]
lines = open("oracle/FILETESTS").read().split("\n")
rows = lines[lines.index("== rows") + 1:]

filetests = {}   # basename -> verdict tail
txtars = {}      # txtar name -> [(pkgpath, tail)]
index = []       # [(landed key, tail)]
seen = set()
for line in rows:
    if not line.strip():
        continue
    f, rest = line.split(" ", 1)
    if f.startswith("gnovm/tests/files/") and f.endswith(".gno"):
        b = os.path.basename(f)
        key = "corpus/tests/" + b
        if key not in seen:
            seen.add(key)
            filetests[b] = rest
            index.append((key, rest))
    elif f.endswith(".txtar"):
        continue
    elif ":" in f:
        t, _, p = f.partition(":")
        if not (t.endswith(".txtar") and "/" in p):
            continue
        key = "corpus/txtar/" + f
        if key not in seen:
            seen.add(key)
            txtars.setdefault(t, []).append((p, rest))
            index.append((key, rest))
    else:
        continue

index_header = [
    "# regenerated from oracle/FILETESTS by check-verdicts.sh; one line per",
    "# landed filetest/txtar-realm. Row shape: <file> <expected> <verdict>",
    "# AGREE|DISAGREE|OTHER [reason] | <tool's message> | expected: <VM message>",
]

gen = {"corpus/VERDICTS": "\n".join(index_header + [k + " " + r for k, r in index]) + "\n"}

for b, rest in sorted(filetests.items()):
    gen["corpus/tests/" + b + ".verdict"] = "\n".join([
        "# gnoprove verdict for %s — regenerated from oracle/FILETESTS by check-verdicts.sh" % b,
        rest,
    ]) + "\n"

for t, rows in sorted(txtars.items()):
    body = ["%s: %s" % (pkg, rest) for pkg, rest in sorted(rows)]
    gen["corpus/txtar/" + t + ".verdict"] = "\n".join([
        "# gnoprove verdicts for %s — regenerated from oracle/FILETESTS by check-verdicts.sh (one line per realm)" % t,
    ] + body) + "\n"

if mode in ("-write", "write"):
    have = set(glob.glob("corpus/tests/*.verdict")) | set(glob.glob("corpus/txtar/*.verdict"))
    for extra in have - set(gen):
        os.remove(extra)
    for p, content in sorted(gen.items()):
        with open(p, "w") as fh:
            fh.write(content)
    print("check-verdicts: wrote VERDICTS + %d sidecars" % (len(gen) - 1))
    sys.exit(0)

bad = 0
have = set(glob.glob("corpus/tests/*.verdict")) | set(glob.glob("corpus/txtar/*.verdict"))
for extra in sorted(have - set(gen)):
    print("check-verdicts: unexpected %s" % extra)
    bad = 1
for p, content in sorted(gen.items()):
    if not os.path.exists(p):
        print("check-verdicts: missing %s" % p)
        bad = 1
    elif open(p).read() != content:
        print("check-verdicts: %s drifted; run: sh scripts/check-verdicts.sh -write" % p)
        bad = 1
if bad:
    sys.exit(1)
print("check-verdicts: VERDICTS + %d sidecars current" % (len(gen) - 1))
PY
