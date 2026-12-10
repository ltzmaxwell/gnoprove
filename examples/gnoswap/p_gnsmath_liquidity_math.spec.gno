// Sidecar formal specification for gno.land/p/gnoswap/gnsmath/v1/liquidity_math.gno
// (unmodified mainnet GnoSwap).
package gnsmath

// @ use "gnoswap/u256_math"
// @ use "gnoswap/consts_math"
// @ use "gnoswap/ufmt"

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && amount0 != nil
// @ requires acc(U256(sqrtRatioAX96), 1/16) && acc(U256(sqrtRatioBX96), 1/16) && acc(U256(amount0), 1/16)
// @ ensures  old(uval(sqrtRatioAX96)) != old(uval(sqrtRatioBX96))
// @ ensures  result != nil && acc(U256(result), 1/4) && 0 <= uval(result) && uval(result) <= 340282366920938463463374607431768211455
// @ ensures  old(uval(sqrtRatioBX96)) > old(uval(sqrtRatioAX96)) ==> uval(result) == (old(uval(amount0)) * ((old(uval(sqrtRatioAX96)) * old(uval(sqrtRatioBX96))) / 79228162514264337593543950336)) / (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))
// @ ensures  old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96)) ==> uval(result) == (old(uval(amount0)) * ((old(uval(sqrtRatioBX96)) * old(uval(sqrtRatioAX96))) / 79228162514264337593543950336)) / (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))
func computeLiquidityForAmount0(sqrtRatioAX96, sqrtRatioBX96, amount0 *u256.Uint) *u256.Uint

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && amount1 != nil
// @ requires acc(U256(sqrtRatioAX96), 1/16) && acc(U256(sqrtRatioBX96), 1/16) && acc(U256(amount1), 1/16)
// @ ensures  old(uval(sqrtRatioAX96)) != old(uval(sqrtRatioBX96))
// @ ensures  result != nil && acc(U256(result), 1/4) && 0 <= uval(result) && uval(result) <= 340282366920938463463374607431768211455
// @ ensures  old(uval(sqrtRatioBX96)) > old(uval(sqrtRatioAX96)) ==> uval(result) == (old(uval(amount1)) * 79228162514264337593543950336) / (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))
// @ ensures  old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96)) ==> uval(result) == (old(uval(amount1)) * 79228162514264337593543950336) / (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))
func computeLiquidityForAmount1(sqrtRatioAX96, sqrtRatioBX96, amount1 *u256.Uint) *u256.Uint

// @ requires sqrtRatioX96 != nil && sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && amount0 != nil && amount1 != nil
// @ requires acc(U256(sqrtRatioX96), 1/2) && acc(U256(sqrtRatioAX96), 1/2) && acc(U256(sqrtRatioBX96), 1/2) && acc(U256(amount0), 1/2) && acc(U256(amount1), 1/2)
// @ ensures  liquidity != nil && acc(U256(liquidity), 1/8) && 0 <= uval(liquidity) && uval(liquidity) <= 340282366920938463463374607431768211455
// @ ensures  (old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96)) && old(uval(sqrtRatioX96)) <= old(uval(sqrtRatioBX96))) ==> uval(liquidity) == (old(uval(amount0)) * ((old(uval(sqrtRatioBX96)) * old(uval(sqrtRatioAX96))) / 79228162514264337593543950336)) / (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))
// @ ensures  (old(uval(sqrtRatioAX96)) < old(uval(sqrtRatioBX96)) && old(uval(sqrtRatioX96)) >= old(uval(sqrtRatioBX96))) ==> uval(liquidity) == (old(uval(amount1)) * 79228162514264337593543950336) / (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))
func GetLiquidityForAmounts(sqrtRatioX96, sqrtRatioAX96, sqrtRatioBX96, amount0, amount1 *u256.Uint) (liquidity *u256.Uint)

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires acc(U256(sqrtRatioAX96), 1/16) && acc(U256(sqrtRatioBX96), 1/16) && acc(U256(liquidity), 1/16)
// @ ensures  result != nil && acc(U256(result), 1/4) && uval(result) >= 0
// @ ensures  (old(uval(sqrtRatioAX96)) == 0 || old(uval(sqrtRatioBX96)) == 0 || old(uval(liquidity)) == 0 || old(uval(sqrtRatioAX96)) == old(uval(sqrtRatioBX96))) ==> uval(result) == 0
// @ ensures  (old(uval(sqrtRatioAX96)) > 0 && old(uval(sqrtRatioBX96)) > old(uval(sqrtRatioAX96)) && 0 < old(uval(liquidity)) && old(uval(liquidity)) <= 340282366920938463463374607431768211455) ==> uval(result) == (((old(uval(liquidity)) * 79228162514264337593543950336) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))) / old(uval(sqrtRatioBX96))) / old(uval(sqrtRatioAX96))
// @ ensures  (old(uval(sqrtRatioBX96)) > 0 && old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96)) && 0 < old(uval(liquidity)) && old(uval(liquidity)) <= 340282366920938463463374607431768211455) ==> uval(result) == (((old(uval(liquidity)) * 79228162514264337593543950336) * (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))) / old(uval(sqrtRatioAX96))) / old(uval(sqrtRatioBX96))
func computeAmount0ForLiquidity(sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint) *u256.Uint

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires acc(U256(sqrtRatioAX96), 1/16) && acc(U256(sqrtRatioBX96), 1/16) && acc(U256(liquidity), 1/16)
// @ ensures  result != nil && acc(U256(result), 1/4) && uval(result) >= 0
// @ ensures  (old(uval(liquidity)) == 0 || old(uval(sqrtRatioAX96)) == old(uval(sqrtRatioBX96))) ==> uval(result) == 0
// @ ensures  old(uval(sqrtRatioBX96)) >= old(uval(sqrtRatioAX96)) ==> uval(result) == (old(uval(liquidity)) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))) / 79228162514264337593543950336
// @ ensures  old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96)) ==> uval(result) == (old(uval(liquidity)) * (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))) / 79228162514264337593543950336
func computeAmount1ForLiquidity(sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint) *u256.Uint

// @ requires sqrtRatioX96 != nil && sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires acc(U256(sqrtRatioX96), 1/2) && acc(U256(sqrtRatioAX96), 1/2) && acc(U256(sqrtRatioBX96), 1/2) && acc(U256(liquidity), 1/2)
// @ ensures  res0 != nil && res1 != nil && acc(U256(res0), 1/8) && acc(U256(res1), 1/8)
// @ ensures  old(uval(liquidity)) == 0 ==> uval(res0) == 0 && uval(res1) == 0
// @ ensures  (old(uval(sqrtRatioX96)) <= old(uval(sqrtRatioAX96)) && old(uval(sqrtRatioX96)) <= old(uval(sqrtRatioBX96))) ==> uval(res1) == 0
// @ ensures  (old(uval(sqrtRatioX96)) >= old(uval(sqrtRatioAX96)) && old(uval(sqrtRatioX96)) >= old(uval(sqrtRatioBX96))) ==> uval(res0) == 0
// @ ensures  (0 < old(uval(liquidity)) && old(uval(liquidity)) <= 340282366920938463463374607431768211455 && 0 < old(uval(sqrtRatioAX96)) && old(uval(sqrtRatioAX96)) < old(uval(sqrtRatioBX96)) && old(uval(sqrtRatioX96)) <= old(uval(sqrtRatioAX96))) ==> uval(res0) == (((old(uval(liquidity)) * 79228162514264337593543950336) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))) / old(uval(sqrtRatioBX96))) / old(uval(sqrtRatioAX96))
// @ ensures  (0 < old(uval(liquidity)) && old(uval(liquidity)) <= 340282366920938463463374607431768211455 && 0 < old(uval(sqrtRatioAX96)) && old(uval(sqrtRatioAX96)) < old(uval(sqrtRatioX96)) && old(uval(sqrtRatioX96)) < old(uval(sqrtRatioBX96))) ==> uval(res0) == (((old(uval(liquidity)) * 79228162514264337593543950336) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioX96)))) / old(uval(sqrtRatioBX96))) / old(uval(sqrtRatioX96)) && uval(res1) == (old(uval(liquidity)) * (old(uval(sqrtRatioX96)) - old(uval(sqrtRatioAX96)))) / 79228162514264337593543950336
// @ ensures  (0 < old(uval(liquidity)) && old(uval(sqrtRatioAX96)) < old(uval(sqrtRatioBX96)) && old(uval(sqrtRatioX96)) >= old(uval(sqrtRatioBX96))) ==> uval(res1) == (old(uval(liquidity)) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))) / 79228162514264337593543950336
func GetAmountsForLiquidity(sqrtRatioX96, sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint) (*u256.Uint, *u256.Uint)

// @ requires x != nil ==> acc(U256(x), 1/2)
// @ requires y != nil ==> acc(I256(y), 1/2)
// @ ensures  x != nil && y != nil
// @ ensures  result != nil && acc(U256(result)) && 0 <= uval(result) && uval(result) <= 340282366920938463463374607431768211455
// @ ensures  old(ival(y)) < 0 ==> uval(result) < old(uval(x)) && uval(result) == old(uval(x)) + old(ival(y))
// @ ensures  old(ival(y)) >= 0 ==> uval(result) >= old(uval(x)) && uval(result) == old(uval(x)) + old(ival(y))
func LiquidityMathAddDelta(x *u256.Uint, y *i256.Int) *u256.Uint

// @ requires a != nil && b != nil && acc(U256(a), 1/32) && acc(U256(b), 1/32)
// @ ensures  res0 != nil && res1 != nil && acc(U256(res0), 1/32) && acc(U256(res1), 1/32)
// @ ensures  (old(uval(a)) <= old(uval(b))) ==> (res0 == a && res1 == b && uval(res0) == old(uval(a)) && uval(res1) == old(uval(b)))
// @ ensures  (old(uval(a)) > old(uval(b))) ==> (res0 == b && res1 == a && uval(res0) == old(uval(b)) && uval(res1) == old(uval(a)))
// @ ensures  uval(res0) <= uval(res1)
func toAscendingOrder(a, b *u256.Uint) (*u256.Uint, *u256.Uint)

// @ requires value != nil && acc(U256(value), 1/128)
// @ ensures  result == value && 0 <= old(uval(value)) && old(uval(value)) <= 340282366920938463463374607431768211455
func SafeConvertToUint128(value *u256.Uint) *u256.Uint
