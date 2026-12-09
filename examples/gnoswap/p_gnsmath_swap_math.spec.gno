// Sidecar formal specification for gno.land/p/gnoswap/gnsmath/v1/swap_math.gno
// (unmodified mainnet GnoSwap).
//
// Proves core Uniswap-V3 / GnoSwap AMM single-tick swap-step invariants:
//   - Nil-pointer rejection and strict feePips < 1,000,000 guard (eliminates
//     division-by-zero in MulDivRoundingUp fee computation)
//   - Valid Q64.96 output price bounds: MIN_SQRT_RATIO <= sqrtRatioNextX96 <= MAX_SQRT_RATIO
//   - Exact-output safety cap: !exactIn ==> amountOut <= |amountRemaining|
//   - Exact-input partial-step fee conservation:
//       exactIn && next != target && amountIn <= amountRemaining ==> amountIn + feeAmount == amountRemaining
//   - Target-reached / exact-output ceiling fee bound (protocol never undercharges by 1 wei):
//       feeAmount * (1_000_000 - feePips) >= amountIn * feePips
//       (feeAmount - 1) * (1_000_000 - feePips) < amountIn * feePips
package gnsmath

// @ use "gnoswap/u256_math"
// @ use "gnoswap/sqrt_price_math"

// @ requires sqrtRatioCurrentX96 != nil ==> uval(sqrtRatioCurrentX96) >= 0
// @ requires sqrtRatioTargetX96 != nil ==> uval(sqrtRatioTargetX96) >= 0
// @ requires liquidity != nil ==> uval(liquidity) >= 0
// @ ensures  sqrtRatioCurrentX96 != nil && sqrtRatioTargetX96 != nil && liquidity != nil && amountRemaining != nil
// @ ensures  feePips < 1000000
// @ ensures  res0 != nil && res1 != nil && res2 != nil && res3 != nil
// @ ensures  uval(res1) >= 0 && uval(res2) >= 0 && uval(res3) >= 0
// @ ensures  4295128739 <= uval(res0) && uval(res0) <= 1461446703485210103287273052203988822378723970342
// @ ensures  ival(amountRemaining) < 0 ==> uval(res2) <= -ival(amountRemaining)
// @ ensures  (ival(amountRemaining) >= 0 && uval(res0) != uval(sqrtRatioTargetX96) && uval(res1) <= ival(amountRemaining)) ==> uval(res1) + uval(res3) == ival(amountRemaining)
// @ ensures  (ival(amountRemaining) < 0 || uval(res0) == uval(sqrtRatioTargetX96)) ==> uval(res3) * (1000000 - feePips) >= uval(res1) * feePips
// @ ensures  (ival(amountRemaining) < 0 || uval(res0) == uval(sqrtRatioTargetX96)) ==> (uval(res3) - 1) * (1000000 - feePips) < uval(res1) * feePips
// @ ensures  uval(sqrtRatioCurrentX96) > 0
// @ ensures  (uval(sqrtRatioCurrentX96) < uval(sqrtRatioTargetX96) && uval(res0) >= uval(sqrtRatioCurrentX96)) ==> uval(res1) * 79228162514264337593543950336 >= uval(liquidity) * (uval(res0) - uval(sqrtRatioCurrentX96))
// @ ensures  (ival(amountRemaining) >= 0 && uval(sqrtRatioCurrentX96) >= uval(sqrtRatioTargetX96) && uval(sqrtRatioCurrentX96) >= uval(res0)) ==> uval(res2) == (uval(liquidity) * (uval(sqrtRatioCurrentX96) - uval(res0))) / 79228162514264337593543950336
func SwapMathComputeSwapStep(
	sqrtRatioCurrentX96 *u256.Uint,
	sqrtRatioTargetX96 *u256.Uint,
	liquidity *u256.Uint,
	amountRemaining *i256.Int,
	feePips uint64,
) (*u256.Uint, *u256.Uint, *u256.Uint, *u256.Uint)

// @ requires sqrtRatioCurrentX96 != nil && sqrtRatioTargetX96 != nil && liquidity != nil && amountRemainingAbs != nil && withoutFeeRateInPips != nil
// @ requires uval(sqrtRatioCurrentX96) >= 0 && uval(sqrtRatioTargetX96) >= 0 && uval(liquidity) >= 0 && uval(amountRemainingAbs) >= 0 && uval(withoutFeeRateInPips) > 0
// @ ensures  res0 != nil && res1 != nil && uval(res0) >= 0 && uval(res1) >= 0
// @ ensures  uval(res1) <= (uval(amountRemainingAbs) * uval(withoutFeeRateInPips)) / 1000000 ==> uval(res0) == uval(sqrtRatioTargetX96)
// @ ensures  uval(res0) != uval(sqrtRatioTargetX96) ==> uval(res1) > (uval(amountRemainingAbs) * uval(withoutFeeRateInPips)) / 1000000
// @ ensures  zeroForOne ==> uval(sqrtRatioCurrentX96) > 0 && uval(sqrtRatioTargetX96) > 0
// @ ensures  (!zeroForOne && uval(sqrtRatioTargetX96) >= uval(sqrtRatioCurrentX96)) ==> uval(res1) * 79228162514264337593543950336 >= uval(liquidity) * (uval(sqrtRatioTargetX96) - uval(sqrtRatioCurrentX96))
func handleExactIn(
	zeroForOne bool,
	sqrtRatioCurrentX96,
	sqrtRatioTargetX96,
	liquidity,
	amountRemainingAbs,
	withoutFeeRateInPips *u256.Uint,
) (*u256.Uint, *u256.Uint)

// @ requires sqrtRatioCurrentX96 != nil && sqrtRatioTargetX96 != nil && liquidity != nil && amountRemainingAbs != nil
// @ requires uval(sqrtRatioCurrentX96) >= 0 && uval(sqrtRatioTargetX96) >= 0 && uval(liquidity) >= 0 && uval(amountRemainingAbs) >= 0
// @ ensures  res0 != nil && res1 != nil && uval(res0) >= 0 && uval(res1) >= 0
// @ ensures  uval(res1) <= uval(amountRemainingAbs) ==> uval(res0) == uval(sqrtRatioTargetX96)
// @ ensures  uval(res0) != uval(sqrtRatioTargetX96) ==> uval(res1) > uval(amountRemainingAbs)
// @ ensures  !zeroForOne ==> uval(sqrtRatioCurrentX96) > 0 && uval(sqrtRatioTargetX96) > 0
// @ ensures  (zeroForOne && uval(sqrtRatioCurrentX96) >= uval(sqrtRatioTargetX96)) ==> uval(res1) == (uval(liquidity) * (uval(sqrtRatioCurrentX96) - uval(sqrtRatioTargetX96))) / 79228162514264337593543950336
func handleExactOut(
	zeroForOne bool,
	sqrtRatioCurrentX96, sqrtRatioTargetX96, liquidity, amountRemainingAbs *u256.Uint,
) (*u256.Uint, *u256.Uint)
