// Sidecar formal specification for gno.land/p/gnoswap/gnsmath/v1/sqrt_price_math.gno
// (unmodified mainnet GnoSwap).
package gnsmath

// @ use "gnoswap/u256_math"
// @ use "gnoswap/consts_math"

// @ ensures result != nil && acc(U256(result)) && uval(result) == 4295128739
func MIN_SQRT_RATIO() *u256.Uint

// @ ensures result != nil && acc(U256(result)) && uval(result) == 1461446703485210103287273052203988822378723970342
func MAX_SQRT_RATIO() *u256.Uint

// @ requires currentSqrtPriceX96 != nil && liquidity != nil && amountToAdd != nil
// @ requires acc(U256(currentSqrtPriceX96), 1/64) && acc(U256(liquidity), 1/64) && acc(U256(amountToAdd), 1/64)
// @ requires uval(currentSqrtPriceX96) > 0 && uval(liquidity) > 0 && uval(amountToAdd) > 0
// @ ensures  result != nil && acc(U256(result), 1/2) && uval(result) >= 0
func getNextPriceAmount0Add(currentSqrtPriceX96, liquidity, amountToAdd *u256.Uint) *u256.Uint

// @ requires currentSqrtPriceX96 != nil && liquidity != nil && amountToRemove != nil
// @ requires acc(U256(currentSqrtPriceX96), 1/64) && acc(U256(liquidity), 1/64) && acc(U256(amountToRemove), 1/64)
// @ requires uval(currentSqrtPriceX96) > 0 && uval(liquidity) > 0 && uval(amountToRemove) > 0
// @ ensures  result != nil && acc(U256(result), 1/2) && uval(result) >= 0
func getNextPriceAmount0Remove(currentSqrtPriceX96, liquidity, amountToRemove *u256.Uint) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amount != nil
// @ requires acc(U256(sqrtPX96), 1/16) && acc(U256(liquidity), 1/16) && acc(U256(amount), 1/16)
// @ requires uval(sqrtPX96) > 0 && uval(liquidity) > 0
// @ ensures  result != nil && acc(U256(result), 1/32) && uval(result) >= 0
// @ ensures  old(uval(amount)) == 0 ==> uval(result) == old(uval(sqrtPX96))
func getNextSqrtPriceFromAmount0RoundingUp(sqrtPX96 *u256.Uint, liquidity *u256.Uint, amount *u256.Uint, add bool) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amount != nil
// @ requires acc(U256(sqrtPX96), 1/64) && acc(U256(liquidity), 1/64) && acc(U256(amount), 1/64)
// @ requires uval(sqrtPX96) > 0 && uval(liquidity) > 0
// @ ensures  result != nil && acc(U256(result), 1/2)
// @ ensures  uval(result) >= old(uval(sqrtPX96))
// @ ensures  uval(result) <= 1461501637330902918203684832716283019655932542975
func getNextPriceAmount1Add(sqrtPX96, liquidity, amount *u256.Uint) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amount != nil
// @ requires acc(U256(sqrtPX96), 1/64) && acc(U256(liquidity), 1/64) && acc(U256(amount), 1/64)
// @ requires uval(sqrtPX96) > 0 && uval(liquidity) > 0
// @ ensures  result != nil && acc(U256(result), 1/2) && uval(result) > 0 && uval(result) <= old(uval(sqrtPX96))
func getNextPriceAmount1Remove(sqrtPX96, liquidity, amount *u256.Uint) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amount != nil
// @ requires acc(U256(sqrtPX96), 1/16) && acc(U256(liquidity), 1/16) && acc(U256(amount), 1/16)
// @ requires uval(sqrtPX96) > 0 && uval(liquidity) > 0
// @ ensures  result != nil && acc(U256(result), 1/32) && uval(result) > 0
// @ ensures  old(uval(amount)) == 0 ==> uval(result) == old(uval(sqrtPX96))
// @ ensures  add ==> uval(result) >= old(uval(sqrtPX96))
// @ ensures  !add ==> uval(result) <= old(uval(sqrtPX96))
func getNextSqrtPriceFromAmount1RoundingDown(sqrtPX96, liquidity, amount *u256.Uint, add bool) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amountIn != nil
// @ requires acc(U256(sqrtPX96), 1/16) && acc(U256(liquidity), 1/16) && acc(U256(amountIn), 1/16)
// @ ensures  old(uval(sqrtPX96)) > 0 && old(uval(liquidity)) > 0
// @ ensures  result != nil && acc(U256(result), 1/32) && uval(result) >= 0
// @ ensures  old(uval(amountIn)) == 0 ==> uval(result) == old(uval(sqrtPX96))
// @ ensures  !zeroForOne ==> uval(result) >= old(uval(sqrtPX96))
func getNextSqrtPriceFromInput(sqrtPX96, liquidity, amountIn *u256.Uint, zeroForOne bool) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amountOut != nil
// @ requires acc(U256(sqrtPX96), 1/16) && acc(U256(liquidity), 1/16) && acc(U256(amountOut), 1/16)
// @ ensures  old(uval(sqrtPX96)) > 0 && old(uval(liquidity)) > 0
// @ ensures  result != nil && acc(U256(result), 1/32) && uval(result) >= 0
// @ ensures  old(uval(amountOut)) == 0 ==> uval(result) == old(uval(sqrtPX96))
// @ ensures  zeroForOne ==> uval(result) > 0 && uval(result) <= old(uval(sqrtPX96))
func getNextSqrtPriceFromOutput(sqrtPX96, liquidity, amountOut *u256.Uint, zeroForOne bool) *u256.Uint

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires acc(U256(sqrtRatioAX96), 1/128) && acc(U256(sqrtRatioBX96), 1/128) && acc(U256(liquidity), 1/128)
// @ ensures  old(uval(sqrtRatioAX96)) > 0 && old(uval(sqrtRatioBX96)) > 0
// @ ensures  result != nil && acc(U256(result), 1/2) && uval(result) >= 0
func getAmount0DeltaHelper(sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint, roundUp bool) *u256.Uint

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires acc(U256(sqrtRatioAX96), 1/128) && acc(U256(sqrtRatioBX96), 1/128) && acc(U256(liquidity), 1/128)
// @ ensures  result != nil && acc(U256(result), 1/2) && uval(result) >= 0
// @ ensures  (roundUp && old(uval(sqrtRatioBX96)) >= old(uval(sqrtRatioAX96))) ==> uval(result) * 79228162514264337593543950336 >= old(uval(liquidity)) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))
// @ ensures  (roundUp && old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96))) ==> uval(result) * 79228162514264337593543950336 >= old(uval(liquidity)) * (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))
// @ ensures  (!roundUp && old(uval(sqrtRatioBX96)) >= old(uval(sqrtRatioAX96))) ==> uval(result) == (old(uval(liquidity)) * (old(uval(sqrtRatioBX96)) - old(uval(sqrtRatioAX96)))) / 79228162514264337593543950336
// @ ensures  (!roundUp && old(uval(sqrtRatioAX96)) > old(uval(sqrtRatioBX96))) ==> uval(result) == (old(uval(liquidity)) * (old(uval(sqrtRatioAX96)) - old(uval(sqrtRatioBX96)))) / 79228162514264337593543950336
func getAmount1DeltaHelper(sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint, roundUp bool) *u256.Uint

// @ requires sqrtRatioAX96 != nil ==> acc(U256(sqrtRatioAX96), 1/2)
// @ requires sqrtRatioBX96 != nil ==> acc(U256(sqrtRatioBX96), 1/2)
// @ requires liquidity != nil ==> acc(I256(liquidity), 1/2)
// @ ensures  sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ ensures  old(uval(sqrtRatioAX96)) > 0 && old(uval(sqrtRatioBX96)) > 0
// @ ensures  result != nil && acc(I256(result))
// @ ensures  -57896044618658097711785492504343953926634992332820282019728792003956564819967 <= ival(result)
// @ ensures  ival(result) <= 57896044618658097711785492504343953926634992332820282019728792003956564819967
// @ ensures  old(ival(liquidity)) < 0 ==> ival(result) <= 0
// @ ensures  old(ival(liquidity)) >= 0 ==> ival(result) >= 0
func GetAmount0Delta(sqrtRatioAX96, sqrtRatioBX96 *u256.Uint, liquidity *i256.Int) *i256.Int

// @ requires sqrtRatioAX96 != nil ==> acc(U256(sqrtRatioAX96), 1/2)
// @ requires sqrtRatioBX96 != nil ==> acc(U256(sqrtRatioBX96), 1/2)
// @ requires liquidity != nil ==> acc(I256(liquidity), 1/2)
// @ ensures  sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ ensures  result != nil && acc(I256(result))
// @ ensures  -57896044618658097711785492504343953926634992332820282019728792003956564819967 <= ival(result)
// @ ensures  ival(result) <= 57896044618658097711785492504343953926634992332820282019728792003956564819967
// @ ensures  old(ival(liquidity)) < 0 ==> ival(result) <= 0
// @ ensures  old(ival(liquidity)) >= 0 ==> ival(result) >= 0
func GetAmount1Delta(sqrtRatioAX96, sqrtRatioBX96 *u256.Uint, liquidity *i256.Int) *i256.Int
