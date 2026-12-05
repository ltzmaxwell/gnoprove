#!/bin/sh
# Runs every example docs/language.md and docs/viper-primer.md mark: a `translates` example must reach
# Viper with no prover (exit 0 and a written .vpr), and a `refuses` example
# must be refused, with the text the marker quotes. The marker sits on the
# line before the fence.
set -e
cd "$(dirname "$0")/.."
BIN=${GNOPROVE_BIN:-$(mktemp -t gnoprove-doc.XXXXXX)}
trap 'rm -f "$BIN"' EXIT
go build -o "$BIN" .
for doc in docs/language.md docs/viper-primer.md; do python3 - "$BIN" "$doc" <<'PY'
import os, re, subprocess, sys, tempfile

bin, doc = sys.argv[1], sys.argv[2]
lines = open(doc).read().split("\n")
mark = re.compile(r'^<!--\s*gnoprove:\s*(translates|refuses)(.*?)\s*-->\s*$')
examples, i = [], 0
while i < len(lines):
    m = mark.match(lines[i].strip())
    if not m:
        i += 1
        continue
    kind, rest = m.group(1), m.group(2).strip()
    text = ""
    if kind == "refuses":
        q = re.match(r'^"([^"]*)"$', rest)
        if not q:
            print("%s:%d: a refuses marker needs a quoted text" % (doc, i + 1))
            sys.exit(1)
        text = q.group(1)
    elif rest:
        print("%s:%d: a translates marker takes no text" % (doc, i + 1))
        sys.exit(1)
    j = i + 1
    while j < len(lines) and not lines[j].strip():
        j += 1
    fence = re.match(r'^```(go|gno)?\s*$', lines[j].strip()) if j < len(lines) else None
    if not fence or not fence.group(1):
        print("%s:%d: no ```go fence follows the marker" % (doc, j + 1))
        sys.exit(1)
    body, j = [], j + 1
    while j < len(lines) and lines[j].strip() != "```":
        body.append(lines[j])
        j += 1
    if j >= len(lines):
        print("%s:%d: the fence is never closed" % (doc, i + 1))
        sys.exit(1)
    examples.append((i + 1, kind, text, "\n".join(body) + "\n"))
    i = j + 1

if not examples:
    print("%s: no gnoprove examples marked" % doc)
    sys.exit(1)

ok = {"translates": 0, "refuses": 0}
wrong = 0
for line, kind, text, src in examples:
    with tempfile.TemporaryDirectory() as d:
        path = os.path.join(d, "example.gno")
        open(path, "w").write(src)
        p = subprocess.run([bin, "-o", "example.vpr", "example.gno"], cwd=d,
                           capture_output=True, text=True)
        out = p.stdout + p.stderr
        if kind == "translates":
            good = p.returncode == 0 and os.path.getsize(os.path.join(d, "example.vpr")) > 0
            why = "exit %d, no Viper written" % p.returncode
            if good:
                # The translator reports refusals, not type errors: a mistyped
                # example must not pass as a translation.
                open(os.path.join(d, "example.go"), "w").write(src)
                tc = subprocess.run(["go", "build", "-o", os.devnull, "example.go"],
                                    cwd=d, capture_output=True, text=True)
                good = tc.returncode == 0
                why = "not well-typed Gno: " + tc.stderr.strip()
        else:
            good = p.returncode != 0 and text in out
            why = "exit %d, refused text absent" % p.returncode
        if good:
            ok[kind] += 1
            print("%s:%d: %s: ok" % (doc, line, kind))
        else:
            wrong += 1
            print("%s:%d: %s: WRONG (%s)" % (doc, line, kind, why))
            print("\n".join("    " + l for l in out.strip().split("\n")))
print("examples: %d translate, %d refuse as written, %d wrong" %
      (ok["translates"], ok["refuses"], wrong))
sys.exit(1 if wrong else 0)
PY
done
