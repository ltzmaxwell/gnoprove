// Exact constant values for gno.land/p/gnoswap/consts/v1 (read directly from
// contract/p/gnoswap/consts/v1/consts.gno).

assume func consts.MinSqrtRatio() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 4295128739

assume func consts.MaxSqrtRatio() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 1461446703485210103287273052203988822378723970342

assume func consts.Q96() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 79228162514264337593543950336

assume func consts.Max160() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 1461501637330902918203684832716283019655932542975

assume func consts.MaxInt256() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 57896044618658097711785492504343953926634992332820282019728792003956564819967

assume func consts.MaxUint128() *uint256.Uint
  ensures result != nil && acc(U256(result)) && uval(result) == 340282366920938463463374607431768211455
