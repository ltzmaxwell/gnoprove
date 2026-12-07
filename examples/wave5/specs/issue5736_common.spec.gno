package issue5736_common

// @ use "uint256/ops"

// @ requires x != nil
// @ ensures  result != nil
func DoLsh(x *u256.Uint, n uint) *u256.Uint
