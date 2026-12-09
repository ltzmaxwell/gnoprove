// Sidecar formal specification for gno.land/p/gnoswap/gnsmath/v1/liquidity_math.gno
// (unmodified mainnet GnoSwap).
//
// Proves Uniswap-V3 / GnoSwap concentrated-liquidity accounting invariants:
//   - LiquidityMathAddDelta: nil rejection, exact signed delta (no wrap-around
//     underflow or overflow), and uint128 upper bound (<= 2^128 - 1)
//   - GetLiquidityForAmounts / computeLiquidityForAmount0/1: identical-tick
//     div-by-zero rejection and uint128 range safety
//   - GetAmountsForLiquidity / computeAmount0/1ForLiquidity: zero-liquidity -> (0, 0),
//     single-sided out-of-range invariants (below range => amount1 == 0,
//     above range => amount0 == 0), and exact Q96 token1 formula
//   - toAscendingOrder & SafeConvertToUint128: exact ordering and uint128 bound
package gnsmath

// @ use "gnoswap/u256_math"
// @ use "gnoswap/consts_math"
// @ use "gnoswap/ufmt"

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && amount0 != nil
// @ requires uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(amount0) >= 0
// @ ensures  uval(sqrtRatioAX96) != uval(sqrtRatioBX96)
// @ ensures  result != nil && 0 <= uval(result) && uval(result) <= 340282366920938463463374607431768211455
// @ ensures  uval(sqrtRatioBX96) > uval(sqrtRatioAX96) ==> uval(result) == (uval(amount0) * ((uval(sqrtRatioAX96) * uval(sqrtRatioBX96)) / 79228162514264337593543950336)) / (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))
// @ ensures  uval(sqrtRatioAX96) > uval(sqrtRatioBX96) ==> uval(result) == (uval(amount0) * ((uval(sqrtRatioBX96) * uval(sqrtRatioAX96)) / 79228162514264337593543950336)) / (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))
func computeLiquidityForAmount0(sqrtRatioAX96, sqrtRatioBX96, amount0 *u256.Uint) *u256.Uint

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && amount1 != nil
// @ requires uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(amount1) >= 0
// @ ensures  uval(sqrtRatioAX96) != uval(sqrtRatioBX96)
// @ ensures  result != nil && 0 <= uval(result) && uval(result) <= 340282366920938463463374607431768211455
// @ ensures  uval(sqrtRatioBX96) > uval(sqrtRatioAX96) ==> uval(result) == (uval(amount1) * 79228162514264337593543950336) / (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))
// @ ensures  uval(sqrtRatioAX96) > uval(sqrtRatioBX96) ==> uval(result) == (uval(amount1) * 79228162514264337593543950336) / (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))
func computeLiquidityForAmount1(sqrtRatioAX96, sqrtRatioBX96, amount1 *u256.Uint) *u256.Uint

// @ requires sqrtRatioX96 != nil && sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && amount0 != nil && amount1 != nil
// @ requires uval(sqrtRatioX96) >= 0 && uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(amount0) >= 0 && uval(amount1) >= 0
// @ ensures  liquidity != nil && 0 <= uval(liquidity) && uval(liquidity) <= 340282366920938463463374607431768211455
// @ ensures  (uval(sqrtRatioAX96) > uval(sqrtRatioBX96) && uval(sqrtRatioX96) <= uval(sqrtRatioBX96)) ==> uval(liquidity) == (uval(amount0) * ((uval(sqrtRatioBX96) * uval(sqrtRatioAX96)) / 79228162514264337593543950336)) / (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))
// @ ensures  (uval(sqrtRatioAX96) < uval(sqrtRatioBX96) && uval(sqrtRatioX96) >= uval(sqrtRatioBX96)) ==> uval(liquidity) == (uval(amount1) * 79228162514264337593543950336) / (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))
func GetLiquidityForAmounts(sqrtRatioX96, sqrtRatioAX96, sqrtRatioBX96, amount0, amount1 *u256.Uint) (liquidity *u256.Uint)

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(liquidity) >= 0
// @ ensures  result != nil && uval(result) >= 0
// @ ensures  (uval(sqrtRatioAX96) == 0 || uval(sqrtRatioBX96) == 0 || uval(liquidity) == 0 || uval(sqrtRatioAX96) == uval(sqrtRatioBX96)) ==> uval(result) == 0
// @ ensures  (uval(sqrtRatioAX96) > 0 && uval(sqrtRatioBX96) > uval(sqrtRatioAX96) && 0 < uval(liquidity) && uval(liquidity) <= 340282366920938463463374607431768211455) ==> uval(result) == (((uval(liquidity) * 79228162514264337593543950336) * (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))) / uval(sqrtRatioBX96)) / uval(sqrtRatioAX96)
// @ ensures  (uval(sqrtRatioBX96) > 0 && uval(sqrtRatioAX96) > uval(sqrtRatioBX96) && 0 < uval(liquidity) && uval(liquidity) <= 340282366920938463463374607431768211455) ==> uval(result) == (((uval(liquidity) * 79228162514264337593543950336) * (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))) / uval(sqrtRatioAX96)) / uval(sqrtRatioBX96)
func computeAmount0ForLiquidity(sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint) *u256.Uint

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(liquidity) >= 0
// @ ensures  result != nil && uval(result) >= 0
// @ ensures  (uval(liquidity) == 0 || uval(sqrtRatioAX96) == uval(sqrtRatioBX96)) ==> uval(result) == 0
// @ ensures  uval(sqrtRatioBX96) >= uval(sqrtRatioAX96) ==> uval(result) == (uval(liquidity) * (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))) / 79228162514264337593543950336
// @ ensures  uval(sqrtRatioAX96) > uval(sqrtRatioBX96) ==> uval(result) == (uval(liquidity) * (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))) / 79228162514264337593543950336
func computeAmount1ForLiquidity(sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint) *u256.Uint

// @ requires sqrtRatioX96 != nil && sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires uval(sqrtRatioX96) >= 0 && uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(liquidity) >= 0
// @ ensures  res0 != nil && res1 != nil && uval(res0) >= 0 && uval(res1) >= 0
// @ ensures  uval(liquidity) == 0 ==> uval(res0) == 0 && uval(res1) == 0
// @ ensures  (uval(sqrtRatioX96) <= uval(sqrtRatioAX96) && uval(sqrtRatioX96) <= uval(sqrtRatioBX96)) ==> uval(res1) == 0
// @ ensures  (uval(sqrtRatioX96) >= uval(sqrtRatioAX96) && uval(sqrtRatioX96) >= uval(sqrtRatioBX96)) ==> uval(res0) == 0
// @ ensures  (0 < uval(liquidity) && uval(liquidity) <= 340282366920938463463374607431768211455 && 0 < uval(sqrtRatioAX96) && uval(sqrtRatioAX96) < uval(sqrtRatioBX96) && uval(sqrtRatioX96) <= uval(sqrtRatioAX96)) ==> uval(res0) == (((uval(liquidity) * 79228162514264337593543950336) * (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))) / uval(sqrtRatioBX96)) / uval(sqrtRatioAX96)
// @ ensures  (0 < uval(liquidity) && uval(liquidity) <= 340282366920938463463374607431768211455 && 0 < uval(sqrtRatioAX96) && uval(sqrtRatioAX96) < uval(sqrtRatioX96) && uval(sqrtRatioX96) < uval(sqrtRatioBX96)) ==> uval(res0) == (((uval(liquidity) * 79228162514264337593543950336) * (uval(sqrtRatioBX96) - uval(sqrtRatioX96))) / uval(sqrtRatioBX96)) / uval(sqrtRatioX96) && uval(res1) == (uval(liquidity) * (uval(sqrtRatioX96) - uval(sqrtRatioAX96))) / 79228162514264337593543950336
// @ ensures  (0 < uval(liquidity) && uval(sqrtRatioAX96) < uval(sqrtRatioBX96) && uval(sqrtRatioX96) >= uval(sqrtRatioBX96)) ==> uval(res1) == (uval(liquidity) * (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))) / 79228162514264337593543950336
func GetAmountsForLiquidity(sqrtRatioX96, sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint) (*u256.Uint, *u256.Uint)

// @ requires x != nil ==> uval(x) >= 0
// @ ensures  x != nil && y != nil
// @ ensures  result != nil && 0 <= uval(result) && uval(result) <= 340282366920938463463374607431768211455
// @ ensures  ival(y) < 0 ==> uval(result) < uval(x) && uval(result) == uval(x) + ival(y)
// @ ensures  ival(y) >= 0 ==> uval(result) >= uval(x) && uval(result) == uval(x) + ival(y)
func LiquidityMathAddDelta(x *u256.Uint, y *i256.Int) *u256.Uint

// @ requires a != nil && b != nil
// @ ensures  res0 != nil && res1 != nil && uval(res0) <= uval(res1)
// @ ensures  (uval(a) <= uval(b)) ==> (res0 == a && res1 == b)
// @ ensures  (uval(a) > uval(b)) ==> (res0 == b && res1 == a)
func toAscendingOrder(a, b *u256.Uint) (*u256.Uint, *u256.Uint)

// @ requires value != nil && uval(value) >= 0
// @ ensures  result == value && 0 <= uval(result) && uval(result) <= 340282366920938463463374607431768211455
func SafeConvertToUint128(value *u256.Uint) *u256.Uint
