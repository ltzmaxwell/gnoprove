#!/usr/bin/env sh
# Differential parity test between unmodified GnoSwap:
#   - p/gnoswap/consts/v1/consts.gno
#   - p/gnoswap/uint256/v1/{arithmetic,bitwise,cmp,fullmath}.gno
#   - p/gnoswap/int256/v1/{int256,arithmetic,conversion}.gno
#   - p/gnoswap/gnsmath/v1/{bit_math,tick_math}.gno
# executed on the real GnoVM and the Lean 4 models in
# lean/GnoLean/{Limbs,BitVec256,BitMath,TickMath}.lean.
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

# Generate deterministic boundary, limb-crossing, overflow, and rounding vectors.
python3 - "$TMP/vectors.txt" <<'PY'
import sys

out = []
MAX_U64  = (1 << 64) - 1
MAX_U128 = (1 << 128) - 1
MAX_I64  = (1 << 63) - 1
MIN_I64  = -(1 << 63)
MAX_I256 = (1 << 255) - 1
MIN_I256 = -(1 << 255)
MAX_U256 = (1 << 256) - 1
Q96      = 1 << 96

# 1. bit_math & tick_math vectors (124)
u256_cases = [
    0, 1, 2, 3, 7, 8, 255, 256,
    (1 << 63) - 1, 1 << 63, MAX_U64, 1 << 64, (1 << 64) + 1,
    (1 << 64) + (1 << 32), (1 << 127) - 1, 1 << 127, MAX_U128, 1 << 128,
    (1 << 128) + (1 << 64), (1 << 191), (1 << 192) - 1, 1 << 192,
    (1 << 192) + (1 << 100), MAX_I256, 1 << 255, MAX_U256,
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
    Q96 - 1, Q96, Q96 + 1,
    1 << 128, 1 << 150,
    1461446703485210103287273052203988822378723970341,
    1461446703485210103287273052203988822378723970342,
]
for p in price_cases:
    out.append(f"tick {p}")

# 2. consts (6)
for cname in ["MinSqrtRatio", "MaxSqrtRatio", "Q96", "Max160", "MaxInt256", "MaxUint128"]:
    out.append(f"const {cname}")

# 3. uint256 limb & udivrem ops (18 ops across boundary + limb-crossing + wrap cases)
out.append("u_zero")
for v in [0, 1, 42, (1 << 63) - 1, 1 << 63, MAX_U64]:
    out.append(f"u_new {v}")

u_pairs = [
    (0, 0), (0, 1), (1, 0), (7, 3), (3, 7),
    (MAX_U64, 1), (MAX_U64, MAX_U64),
    (1 << 64, 1), ((1 << 64) - 1, (1 << 64) + 1),
    (MAX_U128, 1), (MAX_U128, MAX_U128),
    (1 << 192, 1 << 192), (MAX_I256, 1), (MAX_I256, MAX_I256),
    (MAX_U256, 0), (MAX_U256, 1), (MAX_U256, MAX_U256),
    (0x123456789abcdef0_fedcba9876543210_0123456789abcdef_deadbeefcafebabe,
     0xfedcba9876543210_123456789abcdef0_cafebabedeadbeef_0123456789abcdef),
]
for a, b in u_pairs:
    out.append(f"u_add {a} {b}")
    out.append(f"u_addovf {a} {b}")
    out.append(f"u_sub {a} {b}")
    out.append(f"u_mul {a} {b}")
    out.append(f"u_eq {a} {b}")
    out.append(f"u_lt {a} {b}")
    out.append(f"u_lte {a} {b}")
    out.append(f"u_gt {a} {b}")
    out.append(f"u_gte {a} {b}")
    out.append(f"u_div {a} {b}")
    out.append(f"u_divup {a} {b}")

for a in [0, 1, 2, (1 << 32) - 1, 1 << 32, MAX_U64, 1 << 64, MAX_U128, 1 << 160, MAX_U256]:
    out.append(f"u_lsh96 {a}")
    out.append(f"u_iszero {a}")
    out.append(f"u_u64ovf {a}")

muldiv_cases = [
    (0, 0, 1), (7, 3, 2), (7, 3, 3), (10, 20, 0),
    (MAX_U256, 1, 1), (MAX_U256, 2, 2), (MAX_U256, 2, 1),
    (MAX_U256, MAX_U256, MAX_U256), (MAX_U256, MAX_U256, MAX_U256 - 1),
    (MAX_U128, Q96, 1 << 96), (MAX_U128, Q96, (1 << 96) + 1),
    ((1 << 200) + 12345, (1 << 150) + 6789, (1 << 100) + 7),
    (1 << 255, 1 << 255, (1 << 255) + 1),
    (MAX_U256, 3, 3),
]
for a, b, d in muldiv_cases:
    out.append(f"u_muldiv {a} {b} {d}")
    out.append(f"u_muldivup {a} {b} {d}")

# 4. int256 limb & udivrem ops (12 ops across signed boundaries, MinInt256, sign-ext, mul overflow)
out.append("i_zero")
for v in [MIN_I64, MIN_I64 + 1, -100, -1, 0, 1, 100, MAX_I64 - 1, MAX_I64]:
    out.append(f"i_new {v}")

for u in [0, 1, MAX_U64, MAX_U128, MAX_I256, 1 << 255, MAX_U256]:
    out.append(f"i_fromu256 {u}")

i_vals = [
    MIN_I256, MIN_I256 + 1, -(1 << 192), -(1 << 128), -(1 << 64),
    MIN_I64 - 1, MIN_I64, MIN_I64 + 1, -7, -1, 0, 1, 7,
    MAX_I64 - 1, MAX_I64, MAX_I64 + 1, 1 << 64, 1 << 128, 1 << 192,
    MAX_I256 - 1, MAX_I256,
]
for v in i_vals:
    out.append(f"i_isneg {v}")
    out.append(f"i_abs {v}")
    out.append(f"i_isint64 {v}")
    out.append(f"i_int64 {v}")
    out.append(f"i_neg {v}")

i_pairs = [
    (0, 0), (0, -1), (-1, 0), (7, 3), (-7, 3), (7, -3), (-7, -3),
    (MIN_I64, -1), (MIN_I64, 2), (MAX_I64, MAX_I64),
    (1 << 128, 1 << 127), (-(1 << 128), 1 << 127), (-(1 << 128), -(1 << 127)),
    (1 << 128, -(1 << 127)), (1 << 128, (1 << 127) - 1),
    (MAX_I256, 1), (MAX_I256, -1), (MAX_I256, 2),
    (MIN_I256, 1), (MIN_I256, -1), (MIN_I256, 2), (MIN_I256, -2),
    (MIN_I256, MIN_I256), (MAX_I256, MIN_I256),
]
for a, b in i_pairs:
    out.append(f"i_mulovf {a} {b}")
    out.append(f"i_gt {a} {b}")
    out.append(f"i_lt {a} {b}")
    out.append(f"i_div {a} {b}")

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
body.append('\t"gno.land/p/gnoswap/consts/v1"')
body.append('\ti256 "gno.land/p/gnoswap/int256/v1"')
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
body.append('func bstr(b bool) string {')
body.append('\tif b { return "true" }')
body.append('\treturn "false"')
body.append('}')
body.append('')
body.append('func TestLeanDiffParity(t *testing.T) {')
for idx, line in enumerate(lines):
    parts = line.split()
    cmd = parts[0]
    if cmd == "msb":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return strconv.Itoa(int(BitMathMostSignificantBit(u256.MustFromDecimal("{parts[1]}")))) }}))')
    elif cmd == "lsb":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return strconv.Itoa(int(BitMathLeastSignificantBit(u256.MustFromDecimal("{parts[1]}")))) }}))')
    elif cmd == "sqrt":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return TickMathGetSqrtRatioAtTick(int32({parts[1]})).ToString() }}))')
    elif cmd == "tick":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return strconv.Itoa(int(TickMathGetTickAtSqrtRatio(u256.MustFromDecimal("{parts[1]}")))) }}))')
    elif cmd == "const":
        body.append(f'\tprintln("DIFF:{idx}:" + consts.{parts[1]}().ToString())')
    elif cmd == "u_zero":
        body.append(f'\tprintln("DIFF:{idx}:" + u256.Zero().ToString())')
    elif cmd == "u_new":
        body.append(f'\tprintln("DIFF:{idx}:" + u256.NewUint(uint64({parts[1]})).ToString())')
    elif cmd == "u_add":
        body.append(f'\tprintln("DIFF:{idx}:" + new(u256.Uint).Add(u256.MustFromDecimal("{parts[1]}"), u256.MustFromDecimal("{parts[2]}")).ToString())')
    elif cmd == "u_addovf":
        body.append(f'\tprintln("DIFF:{idx}:" + func() string {{ r, o := new(u256.Uint).AddOverflow(u256.MustFromDecimal("{parts[1]}"), u256.MustFromDecimal("{parts[2]}")); return r.ToString() + "," + bstr(o) }}())')
    elif cmd == "u_sub":
        body.append(f'\tprintln("DIFF:{idx}:" + new(u256.Uint).Sub(u256.MustFromDecimal("{parts[1]}"), u256.MustFromDecimal("{parts[2]}")).ToString())')
    elif cmd == "u_mul":
        body.append(f'\tprintln("DIFF:{idx}:" + new(u256.Uint).Mul(u256.MustFromDecimal("{parts[1]}"), u256.MustFromDecimal("{parts[2]}")).ToString())')
    elif cmd == "u_lsh96":
        body.append(f'\tprintln("DIFF:{idx}:" + new(u256.Uint).Lsh(u256.MustFromDecimal("{parts[1]}"), 96).ToString())')
    elif cmd == "u_iszero":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(u256.MustFromDecimal("{parts[1]}").IsZero()))')
    elif cmd == "u_eq":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(u256.MustFromDecimal("{parts[1]}").Eq(u256.MustFromDecimal("{parts[2]}"))))')
    elif cmd == "u_lt":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(u256.MustFromDecimal("{parts[1]}").Lt(u256.MustFromDecimal("{parts[2]}"))))')
    elif cmd == "u_lte":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(u256.MustFromDecimal("{parts[1]}").Lte(u256.MustFromDecimal("{parts[2]}"))))')
    elif cmd == "u_gt":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(u256.MustFromDecimal("{parts[1]}").Gt(u256.MustFromDecimal("{parts[2]}"))))')
    elif cmd == "u_gte":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(u256.MustFromDecimal("{parts[1]}").Gte(u256.MustFromDecimal("{parts[2]}"))))')
    elif cmd == "u_u64ovf":
        body.append(f'\tprintln("DIFF:{idx}:" + func() string {{ v, o := u256.MustFromDecimal("{parts[1]}").Uint64WithOverflow(); return strconv.FormatUint(v, 10) + "," + bstr(o) }}())')
    elif cmd == "u_div":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return new(u256.Uint).Div(u256.MustFromDecimal("{parts[1]}"), u256.MustFromDecimal("{parts[2]}")).ToString() }}))')
    elif cmd == "u_divup":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return u256.DivRoundingUp(u256.MustFromDecimal("{parts[1]}"), u256.MustFromDecimal("{parts[2]}")).ToString() }}))')
    elif cmd == "u_muldiv":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return u256.MulDiv(u256.MustFromDecimal("{parts[1]}"), u256.MustFromDecimal("{parts[2]}"), u256.MustFromDecimal("{parts[3]}")).ToString() }}))')
    elif cmd == "u_muldivup":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return u256.MulDivRoundingUp(u256.MustFromDecimal("{parts[1]}"), u256.MustFromDecimal("{parts[2]}"), u256.MustFromDecimal("{parts[3]}")).ToString() }}))')
    elif cmd == "i_zero":
        body.append(f'\tprintln("DIFF:{idx}:" + i256.Zero().ToString())')
    elif cmd == "i_new":
        body.append(f'\tprintln("DIFF:{idx}:" + i256.NewInt(int64({parts[1]})).ToString())')
    elif cmd == "i_fromu256":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return i256.FromUint256(u256.MustFromDecimal("{parts[1]}")).ToString() }}))')
    elif cmd == "i_isneg":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(i256.MustFromDecimal("{parts[1]}").IsNeg()))')
    elif cmd == "i_abs":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return i256.MustFromDecimal("{parts[1]}").Abs().ToString() }}))')
    elif cmd == "i_mulovf":
        body.append(f'\tprintln("DIFF:{idx}:" + func() string {{ r, o := new(i256.Int).MulOverflow(i256.MustFromDecimal("{parts[1]}"), i256.MustFromDecimal("{parts[2]}")); return r.ToString() + "," + bstr(o) }}())')
    elif cmd == "i_isint64":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(i256.MustFromDecimal("{parts[1]}").IsInt64()))')
    elif cmd == "i_int64":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return strconv.FormatInt(i256.MustFromDecimal("{parts[1]}").Int64(), 10) }}))')
    elif cmd == "i_gt":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(i256.MustFromDecimal("{parts[1]}").Gt(i256.MustFromDecimal("{parts[2]}"))))')
    elif cmd == "i_lt":
        body.append(f'\tprintln("DIFF:{idx}:" + bstr(i256.MustFromDecimal("{parts[1]}").Lt(i256.MustFromDecimal("{parts[2]}"))))')
    elif cmd == "i_neg":
        body.append(f'\tprintln("DIFF:{idx}:" + new(i256.Int).Neg(i256.MustFromDecimal("{parts[1]}")).ToString())')
    elif cmd == "i_div":
        body.append(f'\tprintln("DIFF:{idx}:" + runCatch(func() string {{ return new(i256.Int).Div(i256.MustFromDecimal("{parts[1]}"), i256.MustFromDecimal("{parts[2]}")).ToString() }}))')
    else:
        raise SystemExit(f"unknown cmd: {cmd}")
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

echo "OK: 100% bit-for-bit parity between real GnoVM and Lean 4 across $TOTAL test vectors (uint256 + int256 + consts + bit_math + tick_math)"
