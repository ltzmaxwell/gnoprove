// Machine-verified sibling contracts from gno.land/p/gnoswap/gnsmath/v1/sqrt_price_math.gno
// (proved via examples/gnoswap/p_gnsmath_sqrt_price_math.spec.gno with -verify -vacuity -strict-ai).
//
// Used by p_gnsmath_swap_math.spec.gno to verify swap_math.gno modularly without
// duplicating sqrt_price_math.gno's implementation.

assume func MIN_SQRT_RATIO() *uint256.Uint
  ensures result != nil && uval(result) == 4295128739

assume func MAX_SQRT_RATIO() *uint256.Uint
  ensures result != nil && uval(result) == 1461446703485210103287273052203988822378723970342

assume func getNextSqrtPriceFromInput(sqrtPX96 *uint256.Uint, liquidity *uint256.Uint, amountIn *uint256.Uint, zeroForOne bool) *uint256.Uint
  requires sqrtPX96 != nil && liquidity != nil && amountIn != nil
  requires uval(sqrtPX96) >= 0 && uval(liquidity) >= 0 && uval(amountIn) >= 0
  ensures  uval(sqrtPX96) > 0 && uval(liquidity) > 0
  ensures  result != nil && uval(result) >= 0
  ensures  uval(amountIn) == 0 ==> uval(result) == uval(sqrtPX96)
  ensures  !zeroForOne ==> uval(result) >= uval(sqrtPX96)

assume func getNextSqrtPriceFromOutput(sqrtPX96 *uint256.Uint, liquidity *uint256.Uint, amountOut *uint256.Uint, zeroForOne bool) *uint256.Uint
  requires sqrtPX96 != nil && liquidity != nil && amountOut != nil
  requires uval(sqrtPX96) >= 0 && uval(liquidity) >= 0 && uval(amountOut) >= 0
  ensures  uval(sqrtPX96) > 0 && uval(liquidity) > 0
  ensures  result != nil && uval(result) >= 0
  ensures  uval(amountOut) == 0 ==> uval(result) == uval(sqrtPX96)
  ensures  zeroForOne ==> uval(result) > 0 && uval(result) <= uval(sqrtPX96)

assume func getAmount0DeltaHelper(sqrtRatioAX96 *uint256.Uint, sqrtRatioBX96 *uint256.Uint, liquidity *uint256.Uint, roundUp bool) *uint256.Uint
  requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
  requires uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(liquidity) >= 0
  ensures  uval(sqrtRatioAX96) > 0 && uval(sqrtRatioBX96) > 0
  ensures  result != nil && uval(result) >= 0

assume func getAmount1DeltaHelper(sqrtRatioAX96 *uint256.Uint, sqrtRatioBX96 *uint256.Uint, liquidity *uint256.Uint, roundUp bool) *uint256.Uint
  requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
  requires uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(liquidity) >= 0
  ensures  result != nil && uval(result) >= 0
  ensures  (roundUp && uval(sqrtRatioBX96) >= uval(sqrtRatioAX96)) ==> uval(result) * 79228162514264337593543950336 >= uval(liquidity) * (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))
  ensures  (roundUp && uval(sqrtRatioAX96) > uval(sqrtRatioBX96)) ==> uval(result) * 79228162514264337593543950336 >= uval(liquidity) * (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))
  ensures  (!roundUp && uval(sqrtRatioBX96) >= uval(sqrtRatioAX96)) ==> uval(result) == (uval(liquidity) * (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))) / 79228162514264337593543950336
  ensures  (!roundUp && uval(sqrtRatioAX96) > uval(sqrtRatioBX96)) ==> uval(result) == (uval(liquidity) * (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))) / 79228162514264337593543950336
