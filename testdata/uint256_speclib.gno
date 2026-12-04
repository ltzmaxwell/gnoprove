package uint256demo

import "gno.land/p/onbloc/uint256/v0"

// @ use "uint256/uint256"

// @ requires acc(U256(a), wildcard) && acc(U256(b), wildcard)
// @ ensures  result != nil && acc(U256(result))
// @ ensures  acc(U256(a), wildcard) && acc(U256(b), wildcard)
// @ ensures  !result2 ==> u256(result) == u256(a) + u256(b)
func SafeAdd(a, b *uint256.Uint) (*uint256.Uint, bool) {
	z := uint256.Zero()
	return z.AddOverflow(a, b)
}
