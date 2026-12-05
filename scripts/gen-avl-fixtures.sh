#!/bin/sh
# Rebuilds testdata/avl*.gno from corpus/gno.land/p/nt/avl/v0/avl_read.gno
# and testdata/avlgen/*.spec. A spec names the declarations to keep, in
# order, plus the one twin edit and any appended witness.
#   sh scripts/gen-avl-fixtures.sh            rebuild .gno and .vpr
#   sh scripts/gen-avl-fixtures.sh --check    fail if a committed file differs
#   sh scripts/gen-avl-fixtures.sh --gno-only rebuild .gno, leave .vpr alone
set -eu
cd "$(dirname "$0")/.."
mode=write
case "${1:-}" in
--check) mode=check ;;
--gno-only) mode=gno ;;
"") ;;
*)
	echo "usage: $0 [--check|--gno-only]" >&2
	exit 2
	;;
esac
python3 - "$mode" <<'PY'
import glob
import os
import re
import sys

MODE = sys.argv[1]
CORPUS = "corpus/gno.land/p/nt/avl/v0/avl_read.gno"
SPECS = "testdata/avlgen"
# avl.gno is the hand-written P0.5 skeleton with its own inline Mem; it is
# not an excerpt of avl_read.gno and is listed in avlgen/README.md.
HANDWRITTEN = {"avl.gno"}


def blocks(path):
    """Top-level declarations keyed by a stable name, comments included."""
    lines = open(path).read().splitlines(True)
    anchors = [i for i, l in enumerate(lines)
               if re.match(r"^(func |type |// @ use)", l)]
    starts = []
    for s in anchors:
        c = s
        while c > 0 and lines[c - 1].startswith("//") and (c - 1) not in anchors:
            c -= 1
        starts.append(c)
    # The file header belongs to the package, not to the first declaration.
    starts[0] = anchors[0]
    out = {}
    for j, s in enumerate(anchors):
        e = starts[j + 1] if j + 1 < len(anchors) else len(lines)
        out[name_of(lines[s])] = "".join(lines[starts[j]:e]).rstrip("\n")
    return out


def name_of(first):
    m = re.match(r"func \((\w+) \*?(\w+)\) (\w+)", first)
    if m:
        return m.group(2) + "." + m.group(3)
    m = re.match(r"func (\w+)", first)
    if m:
        return m.group(1)
    m = re.match(r"type (\w+)", first)
    if m:
        return m.group(1)
    if first.startswith("// @ use"):
        return "use"
    raise SystemExit("avlgen: cannot name declaration: " + first)


def parse_spec(text):
    lines = text.splitlines(True)
    pkg = decls = None
    edits = []
    append = ""
    i = 0
    while i < len(lines):
        line = lines[i]
        if line.startswith("package:"):
            pkg = line.split(":", 1)[1].strip()
            i += 1
        elif line.startswith("decls:"):
            decls = line.split(":", 1)[1].split()
            i += 1
        elif line.rstrip("\n") in ("=== edit", "=== edit-all"):
            every = line.rstrip("\n") == "=== edit-all"
            old, new = [], []
            i += 1
            while i < len(lines) and lines[i].rstrip("\n") != "=== new":
                old.append(lines[i])
                i += 1
            i += 1
            while i < len(lines) and not lines[i].startswith("=== "):
                new.append(lines[i])
                i += 1
            edits.append(("".join(old).rstrip("\n"),
                          "".join(new).rstrip("\n"), every))
        elif line.rstrip("\n") == "=== append":
            i += 1
            app = []
            while i < len(lines) and not lines[i].startswith("=== "):
                app.append(lines[i])
                i += 1
            append = "".join(app).rstrip("\n")
        elif line.strip() == "" or line.startswith("#"):
            i += 1
        else:
            raise SystemExit("avlgen: spec line not understood: " + line)
    if pkg is None or decls is None:
        raise SystemExit("avlgen: spec needs package: and decls:")
    return pkg, decls, edits, append


def build(corpus, spec, name):
    pkg, decls, edits, append = parse_spec(open(spec).read())
    for d in decls:
        if d not in corpus:
            raise SystemExit(f"avlgen: {name}: no corpus declaration {d}")
    text = "package " + pkg + "\n\n" + "\n\n".join(corpus[d] for d in decls) + "\n"
    for old, new, every in edits:
        n = text.count(old)
        if n == 0 or (not every and n != 1):
            raise SystemExit(
                f"avlgen: {name}: edit matches {n} times:\n{old[:200]}")
        text = text.replace(old, new)
    if append:
        text = text.rstrip("\n") + "\n\n" + append + "\n"
    return text


def main():
    corpus = blocks(CORPUS)
    seen = set()
    failed = False
    for path in sorted(glob.glob(SPECS + "/*.spec")):
        name = os.path.basename(path)[:-len(".spec")]
        seen.add(name)
        target = os.path.join("testdata", name)
        got = build(corpus, path, name)
        have = open(target).read()
        if got == have:
            continue
        if MODE == "check":
            failed = True
            sys.stderr.write("check-avlgen: %s differs from its spec\n" % target)
            import difflib
            sys.stderr.write("".join(difflib.unified_diff(
                have.splitlines(True), got.splitlines(True), target, target)))
        else:
            with open(target, "w") as f:
                f.write(got)
    for path in sorted(glob.glob("testdata/avl*.gno")):
        base = os.path.basename(path)
        if base not in HANDWRITTEN and base not in seen:
            sys.stderr.write("check-avlgen: %s has no spec\n" % path)
            failed = True
    if failed:
        raise SystemExit(1)


main()
PY
export GOCACHE="${GOCACHE:-$PWD/.gocache}"
if [ "$mode" = check ]; then
	go test -run 'TestGolden$' .
elif [ "$mode" = write ]; then
	go test -run 'TestGolden$' -update .
fi
