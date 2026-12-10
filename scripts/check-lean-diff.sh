#!/usr/bin/env sh
# Differential parity test between unmodified GnoSwap bit_math.gno + tick_math.gno
# executed on the real GnoVM and the Lean 4 models in lean/GnoLean/{BitMath,TickMath}.lean.
#
# Never modifies $GNOSWAP; copies the contract tree into a temporary directory.
#
# Usage:
#   GNOROOT=/path/to/gno GNOSWAP=/path/to/gnoswap sh scripts/check-lean-diff.sh
set -eu

GNOROOT="${GNOROOT:?set GNOROOT=/path/to/gnolang/gno}"
GNOSWAP="${GNOSWAP:?set GNOSWAP=/path/to/gnoswap-labs/gnoswap}"
GNO_BIN="${GNOBIN:-./bin/gno}"
LEAN_DIR="${LEAN_DIR:-lean}"

if [ ! -x "$GNO_BIN" ]; then
  GNO_BIN="$(command -v gno || true)"
fi
if [ -z "$GNO_BIN" ]; then
  echo "error: gno binary not found (set GNOBIN or place binary at ./bin/gno)" >&2
  exit 2
fi

TMP="$(mktemp -d /tmp/gnoprove-lean-diff.XXXXXX)"
trap 'rm -rf "$TMP"' EXIT

# Copy only the minimal GnoSwap packages needed by gnsmath/v1 into an isolated root.
mkdir -p "$TMP/examples/gno.land/p/gnoswap"
touch "$TMP/examples/gno.land/gnowork.toml"
cp -R "$GNOSWAP/contract/p/gnoswap/gnsmath" "$TMP/examples/gno.land/p/gnoswap/"
cp -R "$GNOSWAP/contract/p/gnoswap/uint256" "$TMP/examples/gno.land/p/gnoswap/"
cp -R "$GNOSWAP/contract/p/gnoswap/int256"  "$TMP/examples/gno.land/p/gnoswap/"
cp -R "$GNOSWAP/contract/p/gnoswap/consts"  "$TMP/examples/gno.land/p/gnoswap/"
rm -f "$TMP/examples/gno.land/p/gnoswap/gnsmath/v1/"*_test.gno
# Symlink upstream gno stdlibs & examples/gno.land/p/nt (for ufmt) into temp root.
ln -s "$GNOROOT/gnovm" "$TMP/gnovm"
if [ -d "$GNOROOT/examples/gno.land/p/nt" ]; then
  ln -s "$GNOROOT/examples/gno.land/p/nt" "$TMP/examples/gno.land/p/nt"
fi

# Generate test vectors (deterministic boundary + limb-crossing + single-bit ticks).
python3 - "$TMP/vectors.txt" <<'PY'
import sys

out = []
u256_cases = [
    0, 1, 2, 3, 7, 8, 255, 256,
    (1 << 63) - 1, 1 << 63, (1 << 64) - 1, 1 << 64, (1 << 64) + 1,
    (1 << 64) + (1 << 32), (1 << 127) - 1, 1 << 127, (1 << 128) - 1, 1 << 128,
    (1 << 128) + (1 << 64), (1 << 191), (1 << 192) - 1, 1 << 192,
    (1 << 192) + (1 << 100), (1 << 255) - 1, 1 << 255, (1 << 256) - 1,
    0xdeadbeef00000000123456780000000000000000000000000000000000000000,
    0x0000000000000000000000000000000000000000000000000000000080000000,
]
for v in u256_cases:
    out.append(f"msb {v}")
    out.append(f"lsb {v}")

tick_cases = [
    -887273, -887272, -887271, -500000, -262144, -100000, -65536, -12345,
    -1024, -100, -16, -2, -1, 0, 1, 2, 16, 100, 1024, 12345, 65536,
    100000, 262144, 500000, 887271, 887272, 887273,
]
for b in range(20):
    t = 1 << b
    if t <= 887272:
        tick_cases.extend([-t, t])
for t in sorted(set(tick_cases)):
    out.append(f"sqrt {t}")

price_cases = [
    0, 4295128738, 4295128739, 4295128740,
    1 << 40, 1 << 64,
    79228162514264337593543950335,
    79228162514264337593543950336,
    79228162514264337593543950337,
    1 << 128, 1 << 150,
    1461446703485210103287273052203988822378723970341,
    1461446703485210103287273052203988822378723970342,
]
for p in price_cases:
    out.append(f"tick {p}")

with open(sys.argv[1], "w") as f:
    f.write("\n".join(out) + "\n")
PY

# 1. Run Lean 4 evaluator.
(cd "$LEAN_DIR" && lake exe check-axioms --diff-eval) < "$TMP/vectors.txt" > "$TMP/lean.out"

# 2. Generate a temporary Gno test file that executes the exact same vectors on GnoVM.
python3 - "$TMP/vectors.txt" "$TMP/examples/gno.land/p/gnoswap/gnsmath/v1/lean_diff_parity_test.gno" <<'PY'
import sys

with open(sys.argv[1]) as f:
    lines = [l.strip() for l in f if l.strip()]

body = []
body.append('package gnsmath')
body.append('')
body.append('import (')
body.append('\t"strconv"')
body.append('\t"testing"')
body.append('\tu256 "gno.land/p/gnoswap/uint256/v1"')
body.append(')')
body.append('')
body.append('func runCatch(fn func() string) (res string) {')
body.append('\tdefer func() {')
body.append('\t\tif r := recover(); r != nil {')
body.append('\t\t\tres = "PANIC"')
body.append('\t\t}')
body.append('\t}()')
body.append('\treturn fn()')
body.append('}')
body.append('')
body.append('func TestLeanDiffParity(t *testing.T) {')
for idx, line in enumerate(lines):
    cmd, val = line.split()
    if cmd == "msb":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return strconv.Itoa(int(BitMathMostSignificantBit(u256.MustFromDecimal("{val}")))) }}))')
    elif cmd == "lsb":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return strconv.Itoa(int(BitMathLeastSignificantBit(u256.MustFromDecimal("{val}")))) }}))')
    elif cmd == "sqrt":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return TickMathGetSqrtRatioAtTick(int32({val})).ToString() }}))')
    elif cmd == "tick":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return strconv.Itoa(int(TickMathGetTickAtSqrtRatio(u256.MustFromDecimal("{val}")))) }}))')
body.append('}')

with open(sys.argv[2], "w") as f:
    f.write("\n".join(body) + "\n")
PY

GNO_BIN="$(cd "$(dirname "$GNO_BIN")" && pwd)/$(basename "$GNO_BIN")"
(cd "$TMP/examples/gno.land/p/gnoswap/gnsmath/v1" && "$GNO_BIN" test -root-dir "$TMP" -v -run TestLeanDiffParity .) > "$TMP/gnovm.raw" 2>&1 || {
  echo "GnoVM test failed:" >&2
  cat "$TMP/gnovm.raw" >&2
  exit 1
}

grep '^DIFF:' "$TMP/gnovm.raw" | sed 's/^DIFF:[0-9]*://' > "$TMP/gnovm.out"

TOTAL="$(wc -l < "$TMP/vectors.txt" | tr -d ' ')"
GNO_LINES="$(wc -l < "$TMP/gnovm.out" | tr -d ' ')"
LEAN_LINES="$(wc -l < "$TMP/lean.out" | tr -d ' ')"

if [ "$GNO_LINES" != "$TOTAL" ] || [ "$LEAN_LINES" != "$TOTAL" ]; then
  echo "FAIL: line count mismatch (vectors=$TOTAL, gnovm=$GNO_LINES, lean=$LEAN_LINES)" >&2
  exit 1
fi

if ! diff -u "$TMP/gnovm.out" "$TMP/lean.out" > "$TMP/diff.txt"; then
  echo "FAIL: GnoVM vs Lean 4 parity mismatch!" >&2
  paste -d '|' "$TMP/vectors.txt" "$TMP/gnovm.out" "$TMP/lean.out" | awk -F'|' '$2 != $3 {print "  MISMATCH:", $1, "gnovm=" $2, "lean=" $3}' >&2
  exit 1
fi

echo "OK: 100% bit-for-bit parity between real GnoVM and Lean 4 across $TOTAL test vectors (bit_math.gno + tick_math.gno)"
