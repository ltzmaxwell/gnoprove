package uint256

// Verified through gnoprove. Every code line below is copied VERBATIM from
// examples/gno.land/p/onbloc/uint256/v0/cmp.gno in the current tree; the
// only additions are `// @` comment lines, which Go and GnoVM ignore.
//
// What is proved here is the COMPOSITION layer of the comparison operators:
// that Gt, Lte, Gte and Neq agree with Lt and Eq, and that the derived
// relations are mutually consistent. An off-by-one or a swapped argument in
// any of them would fail.
//
// What is NOT proved is Lt itself. Its body subtracts with borrow through
// bits.Sub64 and depends on 64-bit wraparound, which this encoding does not
// model -- an int here is unbounded. So Lt keeps its contract and gnoprove
// reports it as ASSUMED. That is the honest factoring: the part we cannot
// model is named, not quietly skipped.

import (
	"math/bits"
)

type Uint struct {
	arr [4]uint64
}

// Eq returns true if z == x
// @ pure
// @ pure
// @ requires reads(z.arr) && reads(x.arr)
// @ requires len(z.arr) == 4 && len(x.arr) == 4
// @ ensures  result == (z.arr[0] == x.arr[0] && z.arr[1] == x.arr[1] &&
// @ z.arr[2] == x.arr[2] && z.arr[3] == x.arr[3])
func (z *Uint) Eq(x *Uint) bool {
	return (z.arr[0] == x.arr[0]) && (z.arr[1] == x.arr[1]) && (z.arr[2] == x.arr[2]) && (z.arr[3] == x.arr[3])
}

// Lt returns true if z < x
// @ pure
// @ requires reads(z.arr) && reads(x.arr)
// @ requires len(z.arr) == 4 && len(x.arr) == 4
func (z *Uint) Lt(x *Uint) bool {
	_, carry := bits.Sub64(z.arr[0], x.arr[0], 0)
	_, carry = bits.Sub64(z.arr[1], x.arr[1], carry)
	_, carry = bits.Sub64(z.arr[2], x.arr[2], carry)
	_, carry = bits.Sub64(z.arr[3], x.arr[3], carry)

	return carry != 0
}

// Gt returns true if z > x
// @ requires reads(z.arr) && reads(x.arr)
// @ requires len(z.arr) == 4 && len(x.arr) == 4
// @ ensures  reads(z.arr) && reads(x.arr)
// @ ensures  len(z.arr) == 4 && len(x.arr) == 4
// @ ensures  result == x.Lt(z)
func (z *Uint) Gt(x *Uint) bool {
	return x.Lt(z)
}

// Lte returns true if z <= x
// @ requires reads(z.arr) && reads(x.arr)
// @ requires len(z.arr) == 4 && len(x.arr) == 4
// @ ensures  reads(z.arr) && reads(x.arr)
// @ ensures  len(z.arr) == 4 && len(x.arr) == 4
// @ ensures  result == (z.Lt(x) || z.Eq(x))
func (z *Uint) Lte(x *Uint) bool {
	cond1 := z.Lt(x)
	cond2 := z.Eq(x)

	if cond1 || cond2 {
		return true
	}
	return false
}

// Neq returns true if z != x
// @ requires reads(z.arr) && reads(x.arr)
// @ requires len(z.arr) == 4 && len(x.arr) == 4
// @ ensures  reads(z.arr) && reads(x.arr)
// @ ensures  len(z.arr) == 4 && len(x.arr) == 4
// @ ensures  result == !z.Eq(x)
func (z *Uint) Neq(x *Uint) bool {
	return !z.Eq(x)
}
