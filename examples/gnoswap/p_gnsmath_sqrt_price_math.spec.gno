// Sidecar formal specification for gno.land/p/gnoswap/gnsmath/v1/sqrt_price_math.gno
// (unmodified mainnet GnoSwap).
//
// Proves Uniswap-V3-style concentrated-liquidity sqrt-price & token-delta invariants:
//   - MIN_SQRT_RATIO / MAX_SQRT_RATIO exact Q64.96 bounds
//   - Zero-divisor safety across all MulDiv / MulDivRoundingUp / DivRoundingUp calls
//   - Price monotonicity and MaxUint160 / positivity bounds for token1 price updates
//   - Exact Q96 formula and rounding direction for getAmount1DeltaHelper
//   - Nil-input rejection, sign preservation, and signed int256 range safety for
//     exported GetAmount0Delta and GetAmount1Delta
package gnsmath

// @ use "gnoswap/u256_math"
// @ use "gnoswap/consts_math"

// @ ensures result != nil && uval(result) == 4295128739
func MIN_SQRT_RATIO() *u256.Uint

// @ ensures result != nil && uval(result) == 1461446703485210103287273052203988822378723970342
func MAX_SQRT_RATIO() *u256.Uint

// @ requires currentSqrtPriceX96 != nil && liquidity != nil && amountToAdd != nil
// @ requires uval(currentSqrtPriceX96) > 0 && uval(liquidity) > 0 && uval(amountToAdd) > 0
// @ ensures  result != nil && uval(result) >= 0
func getNextPriceAmount0Add(currentSqrtPriceX96, liquidity, amountToAdd *u256.Uint) *u256.Uint

// @ requires currentSqrtPriceX96 != nil && liquidity != nil && amountToRemove != nil
// @ requires uval(currentSqrtPriceX96) > 0 && uval(liquidity) > 0 && uval(amountToRemove) > 0
// @ ensures  result != nil && uval(result) >= 0
func getNextPriceAmount0Remove(currentSqrtPriceX96, liquidity, amountToRemove *u256.Uint) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amount != nil
// @ requires uval(sqrtPX96) > 0 && uval(liquidity) > 0 && uval(amount) >= 0
// @ ensures  result != nil && uval(result) >= 0
// @ ensures  uval(amount) == 0 ==> uval(result) == uval(sqrtPX96)
func getNextSqrtPriceFromAmount0RoundingUp(sqrtPX96 *u256.Uint, liquidity *u256.Uint, amount *u256.Uint, add bool) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amount != nil
// @ requires uval(sqrtPX96) > 0 && uval(liquidity) > 0 && uval(amount) >= 0
// @ ensures  result != nil
// @ ensures  uval(result) >= uval(sqrtPX96)
// @ ensures  uval(result) <= 1461501637330902918203684832716283019655932542975
func getNextPriceAmount1Add(sqrtPX96, liquidity, amount *u256.Uint) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amount != nil
// @ requires uval(sqrtPX96) > 0 && uval(liquidity) > 0 && uval(amount) >= 0
// @ ensures  result != nil && uval(result) > 0 && uval(result) <= uval(sqrtPX96)
func getNextPriceAmount1Remove(sqrtPX96, liquidity, amount *u256.Uint) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amount != nil
// @ requires uval(sqrtPX96) > 0 && uval(liquidity) > 0 && uval(amount) >= 0
// @ ensures  result != nil && uval(result) > 0
// @ ensures  uval(amount) == 0 ==> uval(result) == uval(sqrtPX96)
// @ ensures  add ==> uval(result) >= uval(sqrtPX96)
// @ ensures  !add ==> uval(result) <= uval(sqrtPX96)
func getNextSqrtPriceFromAmount1RoundingDown(sqrtPX96, liquidity, amount *u256.Uint, add bool) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amountIn != nil
// @ requires uval(sqrtPX96) >= 0 && uval(liquidity) >= 0 && uval(amountIn) >= 0
// @ ensures  uval(sqrtPX96) > 0 && uval(liquidity) > 0
// @ ensures  result != nil && uval(result) >= 0
// @ ensures  uval(amountIn) == 0 ==> uval(result) == uval(sqrtPX96)
// @ ensures  !zeroForOne ==> uval(result) >= uval(sqrtPX96)
func getNextSqrtPriceFromInput(sqrtPX96, liquidity, amountIn *u256.Uint, zeroForOne bool) *u256.Uint

// @ requires sqrtPX96 != nil && liquidity != nil && amountOut != nil
// @ requires uval(sqrtPX96) >= 0 && uval(liquidity) >= 0 && uval(amountOut) >= 0
// @ ensures  uval(sqrtPX96) > 0 && uval(liquidity) > 0
// @ ensures  result != nil && uval(result) >= 0
// @ ensures  uval(amountOut) == 0 ==> uval(result) == uval(sqrtPX96)
// @ ensures  zeroForOne ==> uval(result) > 0 && uval(result) <= uval(sqrtPX96)
func getNextSqrtPriceFromOutput(sqrtPX96, liquidity, amountOut *u256.Uint, zeroForOne bool) *u256.Uint

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(liquidity) >= 0
// @ ensures  uval(sqrtRatioAX96) > 0 && uval(sqrtRatioBX96) > 0
// @ ensures  result != nil && uval(result) >= 0
func getAmount0DeltaHelper(sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint, roundUp bool) *u256.Uint

// @ requires sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ requires uval(sqrtRatioAX96) >= 0 && uval(sqrtRatioBX96) >= 0 && uval(liquidity) >= 0
// @ ensures  result != nil && uval(result) >= 0
// @ ensures  (roundUp && uval(sqrtRatioBX96) >= uval(sqrtRatioAX96)) ==> uval(result) * 79228162514264337593543950336 >= uval(liquidity) * (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))
// @ ensures  (roundUp && uval(sqrtRatioAX96) > uval(sqrtRatioBX96)) ==> uval(result) * 79228162514264337593543950336 >= uval(liquidity) * (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))
// @ ensures  (!roundUp && uval(sqrtRatioBX96) >= uval(sqrtRatioAX96)) ==> uval(result) == (uval(liquidity) * (uval(sqrtRatioBX96) - uval(sqrtRatioAX96))) / 79228162514264337593543950336
// @ ensures  (!roundUp && uval(sqrtRatioAX96) > uval(sqrtRatioBX96)) ==> uval(result) == (uval(liquidity) * (uval(sqrtRatioAX96) - uval(sqrtRatioBX96))) / 79228162514264337593543950336
func getAmount1DeltaHelper(sqrtRatioAX96, sqrtRatioBX96, liquidity *u256.Uint, roundUp bool) *u256.Uint

// @ requires sqrtRatioAX96 != nil ==> uval(sqrtRatioAX96) >= 0
// @ requires sqrtRatioBX96 != nil ==> uval(sqrtRatioBX96) >= 0
// @ ensures  sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ ensures  uval(sqrtRatioAX96) > 0 && uval(sqrtRatioBX96) > 0
// @ ensures  result != nil
// @ ensures  -57896044618658097711785492504343953926634992332820282019728792003956564819967 <= ival(result)
// @ ensures  ival(result) <= 57896044618658097711785492504343953926634992332820282019728792003956564819967
// @ ensures  ival(liquidity) < 0 ==> ival(result) <= 0
// @ ensures  ival(liquidity) >= 0 ==> ival(result) >= 0
func GetAmount0Delta(sqrtRatioAX96, sqrtRatioBX96 *u256.Uint, liquidity *i256.Int) *i256.Int

// @ requires sqrtRatioAX96 != nil ==> uval(sqrtRatioAX96) >= 0
// @ requires sqrtRatioBX96 != nil ==> uval(sqrtRatioBX96) >= 0
// @ ensures  sqrtRatioAX96 != nil && sqrtRatioBX96 != nil && liquidity != nil
// @ ensures  result != nil
// @ ensures  -57896044618658097711785492504343953926634992332820282019728792003956564819967 <= ival(result)
// @ ensures  ival(result) <= 57896044618658097711785492504343953926634992332820282019728792003956564819967
// @ ensures  ival(liquidity) < 0 ==> ival(result) <= 0
// @ ensures  ival(liquidity) >= 0 ==> ival(result) >= 0
func GetAmount1Delta(sqrtRatioAX96, sqrtRatioBX96 *u256.Uint, liquidity *i256.Int) *i256.Int
