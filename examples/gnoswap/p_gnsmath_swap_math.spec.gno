// Sidecar formal specification for gno.land/p/gnoswap/gnsmath/v1/swap_math.gno
// (unmodified mainnet GnoSwap).
package gnsmath

// @ use "gnoswap/u256_math"
// @ use "gnoswap/sqrt_price_math"

// @ requires sqrtRatioCurrentX96 != nil ==> acc(U256(sqrtRatioCurrentX96), 1/2)
// @ requires sqrtRatioTargetX96 != nil ==> acc(U256(sqrtRatioTargetX96), 1/2)
// @ requires liquidity != nil ==> acc(U256(liquidity), 1/2)
// @ requires amountRemaining != nil ==> acc(I256(amountRemaining), 1/2)
// @ ensures  sqrtRatioCurrentX96 != nil && sqrtRatioTargetX96 != nil && liquidity != nil && amountRemaining != nil
// @ ensures  feePips < 1000000
// @ ensures  res0 != nil && res1 != nil && res2 != nil && res3 != nil
// @ ensures  acc(U256(res0), 1/128) && acc(U256(res1), 1/128) && acc(U256(res2), 1/128) && acc(U256(res3), 1/128)
// @ ensures  4295128739 <= uval(res0) && uval(res0) <= 1461446703485210103287273052203988822378723970342
// @ ensures  old(ival(amountRemaining)) < 0 ==> uval(res2) <= -old(ival(amountRemaining))
// @ ensures  (old(ival(amountRemaining)) >= 0 && uval(res0) != old(uval(sqrtRatioTargetX96)) && uval(res1) <= old(ival(amountRemaining))) ==> uval(res1) + uval(res3) == old(ival(amountRemaining))
// @ ensures  (old(ival(amountRemaining)) < 0 || uval(res0) == old(uval(sqrtRatioTargetX96))) ==> uval(res3) * (1000000 - feePips) >= uval(res1) * feePips
// @ ensures  (old(ival(amountRemaining)) < 0 || uval(res0) == old(uval(sqrtRatioTargetX96))) ==> (uval(res3) - 1) * (1000000 - feePips) < uval(res1) * feePips
// @ ensures  old(uval(sqrtRatioCurrentX96)) > 0
// @ ensures  (old(uval(sqrtRatioCurrentX96)) < old(uval(sqrtRatioTargetX96)) && uval(res0) >= old(uval(sqrtRatioCurrentX96))) ==> uval(res1) * 79228162514264337593543950336 >= old(uval(liquidity)) * (uval(res0) - old(uval(sqrtRatioCurrentX96)))
// @ ensures  (old(ival(amountRemaining)) >= 0 && old(uval(sqrtRatioCurrentX96)) >= old(uval(sqrtRatioTargetX96)) && old(uval(sqrtRatioCurrentX96)) >= uval(res0)) ==> uval(res2) == (old(uval(liquidity)) * (old(uval(sqrtRatioCurrentX96)) - uval(res0))) / 79228162514264337593543950336
func SwapMathComputeSwapStep(
	sqrtRatioCurrentX96 *u256.Uint,
	sqrtRatioTargetX96 *u256.Uint,
	liquidity *u256.Uint,
	amountRemaining *i256.Int,
	feePips uint64,
) (*u256.Uint, *u256.Uint, *u256.Uint, *u256.Uint)

// @ requires sqrtRatioCurrentX96 != nil && sqrtRatioTargetX96 != nil && liquidity != nil && amountRemainingAbs != nil && withoutFeeRateInPips != nil
// @ requires acc(U256(sqrtRatioCurrentX96), 1/8) && acc(U256(sqrtRatioTargetX96), 1/8) && acc(U256(liquidity), 1/8) && acc(U256(amountRemainingAbs), 1/8) && acc(U256(withoutFeeRateInPips), 1/8)
// @ requires uval(withoutFeeRateInPips) > 0
// @ ensures  res0 != nil && res1 != nil && acc(U256(res0), 1/32) && acc(U256(res1), 1/32)
// @ ensures  uval(res1) <= (old(uval(amountRemainingAbs)) * old(uval(withoutFeeRateInPips))) / 1000000 ==> uval(res0) == old(uval(sqrtRatioTargetX96))
// @ ensures  uval(res0) != old(uval(sqrtRatioTargetX96)) ==> uval(res1) > (old(uval(amountRemainingAbs)) * old(uval(withoutFeeRateInPips))) / 1000000
// @ ensures  zeroForOne ==> old(uval(sqrtRatioCurrentX96)) > 0 && old(uval(sqrtRatioTargetX96)) > 0
// @ ensures  (!zeroForOne && old(uval(sqrtRatioTargetX96)) >= old(uval(sqrtRatioCurrentX96))) ==> uval(res1) * 79228162514264337593543950336 >= old(uval(liquidity)) * (old(uval(sqrtRatioTargetX96)) - old(uval(sqrtRatioCurrentX96)))
func handleExactIn(
	zeroForOne bool,
	sqrtRatioCurrentX96,
	sqrtRatioTargetX96,
	liquidity,
	amountRemainingAbs,
	withoutFeeRateInPips *u256.Uint,
) (*u256.Uint, *u256.Uint)

// @ requires sqrtRatioCurrentX96 != nil && sqrtRatioTargetX96 != nil && liquidity != nil && amountRemainingAbs != nil
// @ requires acc(U256(sqrtRatioCurrentX96), 1/8) && acc(U256(sqrtRatioTargetX96), 1/8) && acc(U256(liquidity), 1/8) && acc(U256(amountRemainingAbs), 1/8)
// @ ensures  res0 != nil && res1 != nil && acc(U256(res0), 1/32) && acc(U256(res1), 1/32)
// @ ensures  uval(res1) <= old(uval(amountRemainingAbs)) ==> uval(res0) == old(uval(sqrtRatioTargetX96))
// @ ensures  uval(res0) != old(uval(sqrtRatioTargetX96)) ==> uval(res1) > old(uval(amountRemainingAbs))
// @ ensures  !zeroForOne ==> old(uval(sqrtRatioCurrentX96)) > 0 && old(uval(sqrtRatioTargetX96)) > 0
// @ ensures  (zeroForOne && old(uval(sqrtRatioCurrentX96)) >= old(uval(sqrtRatioTargetX96))) ==> uval(res1) == (old(uval(liquidity)) * (old(uval(sqrtRatioCurrentX96)) - old(uval(sqrtRatioTargetX96)))) / 79228162514264337593543950336
func handleExactOut(
	zeroForOne bool,
	sqrtRatioCurrentX96, sqrtRatioTargetX96, liquidity, amountRemainingAbs *u256.Uint,
) (*u256.Uint, *u256.Uint)
