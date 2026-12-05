#!/bin/sh
# Every INTERNAL self-check line (a file that contradicts itself, which the
# backend would reject whole) fails this script. Usage: check-faults.sh
# [root,root,...]; default the three corpora measure.sh reports on. Each file
# is translated as -report does (one file, _test and filetests skipped), but
# without -check: the self-check needs no backend, so no Docker here.
set -e
cd "$(dirname "$0")/.."
GNO=$(cd "${GNO:-${GNOROOT:-../gno}}" && pwd)
ROOTS=${1:-$GNO/examples/gno.land/p,$GNO/examples/gno.land/r,$GNO/gnovm/stdlibs}
BIN=$(mktemp -t gnoprove-faults.XXXXXX)
OUT=$(mktemp -d -t gnoprove-faults.XXXXXX)
trap 'rm -rf "$BIN" "$OUT"' EXIT
# The Z3 get-z3.sh fetched, if any; unused without -check, passed for parity.
Z3BIN=${GNOPROVE_Z3:-$HOME/.gnoprove/z3}/bin
[ -x "$Z3BIN/z3" ] || Z3BIN=
echo "check-faults: z3 ${Z3BIN:-from the gobra image}" >&2
go build -o "$BIN" .

echo "$ROOTS" | tr ',' '\n' | while read -r root; do
  [ -n "$root" ] && find "$root" -name '*.gno' ! -name '*_test.gno' ! -path '*/filetests/*'
done | sort > "$OUT/files"
[ -s "$OUT/files" ] || { echo "check-faults: no .gno files under $ROOTS"; exit 1; }

# One translation per file, in parallel; INTERNAL lines are kept per file.
BIN="$BIN" OUT="$OUT" Z3BIN="$Z3BIN" xargs -P 4 -I{} sh -c \
  '"$BIN" ${Z3BIN:+-z3 "$Z3BIN"} -partial -o "$OUT/x.$$.vpr" "$1" 2>&1 | sed -n "s|^INTERNAL: |$1: INTERNAL: |p" >> "$OUT/faults.$$"' _ {} < "$OUT/files"
cat "$OUT"/faults.* 2>/dev/null | sort > "$OUT/faults" || true
n=$(wc -l < "$OUT/files" | tr -d ' ')
if [ -s "$OUT/faults" ]; then
  cat "$OUT/faults"
  echo "check-faults: $(cut -d: -f1 "$OUT/faults" | sort -u | wc -l | tr -d ' ') of $n files contradict themselves"
  exit 1
fi
echo "check-faults: $n files, no INTERNAL fault"
