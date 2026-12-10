// Machine-verified sibling contracts from gno.land/p/gnoswap/gnsmath/v1/sqrt_price_math.gno
// (proved via examples/gnoswap/p_gnsmath_sqrt_price_math.spec.gno with -verify -vacuity -strict-ai).

assume func MIN_SQRT_RATIO() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 4295128739

assume func MAX_SQRT_RATIO() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 1461446703485210103287273052203988822378723970342

assume func getNextSqrtPriceFromInput(sqrtPX96 *uint256.Uint, liquidity *uint256.Uint, amountIn *uint256.Uint, zeroForOne bool) *uint256.Uint
  requires sqrtPX96 != nil && liquidity != nil && amountIn != nil
  requires acc(U256(sqrtPX96), 1/16) && acc(U256(liquidity), 1/16) && acc(U256(amountIn), 1/16)
  ensures  old(uval(sqrtPX96)) > 0 && old(uval(liquidity)) > 0
  ensures  result != nil && acc(U256(result), 1/32) && uval(result) >= 0
  ensures  old(uval(amountIn)) == 0 ==> uval(result) == old(uval(sqrtPX96))
  ensures  !zeroForOne ==> uval(result) >= old(uval(sqrtPX96))

assume func getNextSqrtPriceFromOutput(sqrtPX96 *uint256.Uint, liquidity *uint256.Uint, amountOut *uint256.Uint, zeroForOne bool) *uint256.Uint
  requires sqrtPX96 != nil && liquidity != nil && amountOut != nil
  requires acc(U256(sqrtPX96), 1/16) && acc(U256(liquidity), 1/16) && acc(U256(amountOut), 1/16)
  ensures  old(uval(sqrtPX96)) > 0 && old(uval(liquidity)) > 0
  ensures  result != nil && acc(U256(result), 1/32) && uval(result) >= 0
  ensures  old(uval(amountOut)) == 0 ==> uval(result) == old(uval(sqrtPX96))
  ensures  zeroForOne ==> uval(result) > 0 && uval(result) <= old(uval(sqrtPX96))

assume func getAmount0DeltaHelper(sqrtRatioAX96 *uint256.Uint, sqrtRatioBX96 *uint256.Uint, liquidity *uint256.Uint, roundUp bool) *uint256.Uint
  requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
  requires acc(U256(sqrtRatioAX96), 1/128) && acc(U256(sqrtRatioBX96), 1/128) && acc(U256(liquidity), 1/128)
  ensures  old(uval(sqrtRatioAX96)) > 0 && old(uval(sqrtRatioBX96)) > 0
  ensures  result != nil && acc(U256(result), 1/2) && uval(result) >= 0

assume func getAmount1DeltaHelper(sqrtRatioAX96 *uint256.Uint, sqrtRatioBX96 *uint256.Uint, liquidity *uint256.Uint, roundUp bool) *uint256.Uint
  requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
  requires acc(U256(sqrtRatioAX96), 1/128) && acc(U256(sqrtRatioBX96), 1/128) && acc(U256(liquidity), 1/128)
  ensures  result != nil && acc(U256(result), 1/2) && uval(result) >= 0
  ensures  (roundUp && old(uval(sqrtRatioBX96)) >= old(uval(sqrtRatioAX96))) ==> uval(result) * 79228162514264337593543950336 >= old(uval(liquidity)) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))
  ensures  (roundUp && old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96))) ==> uval(result) * 79228162514264337593543950336 >= old(uval(liquidity)) * (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))
  ensures  (!roundUp && old(uval(sqrtRatioBX96)) >= old(uval(sqrtRatioAX96))) ==> uval(result) == (old(uval(liquidity)) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))) / 79228162514264337593543950336
  ensures  (!roundUp && old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96))) ==> uval(result) == (old(uval(liquidity)) * (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))) / 79228162514264337593543950336
