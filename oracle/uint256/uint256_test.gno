package uint256oracle

import (
	"math"
	"testing"

	"gno.land/p/onbloc/uint256/v0"
)

var smallVals = []uint64{0, 1, 2, 7, 100, 1000000, math.MaxUint32}

func TestConstructorsAndClone(t *testing.T) {
	// assume func uint256.Zero() *uint256.Uint
	//   ensures result != nil && acc(U256(result)) && u256(result) == 0
	if z := uint256.Zero(); z == nil || z.Uint64() != 0 || !z.IsZero() {
		t.Errorf("Zero() = %v", z)
	}

	// assume func uint256.One() *uint256.Uint
	//   ensures result != nil && acc(U256(result)) && u256(result) == 1
	if o := uint256.One(); o == nil || o.Uint64() != 1 || o.IsZero() {
		t.Errorf("One() = %v", o)
	}

	for _, v := range append(smallVals, math.MaxUint64) {
		// assume func uint256.NewUint(val uint64) *uint256.Uint
		//   ensures result != nil && acc(U256(result)) && u256(result) == val
		if u := uint256.NewUint(v); u == nil || u.Uint64() != v {
			t.Errorf("NewUint(%d) = %v", v, u)
		}

		orig := uint256.NewUint(v)
		// assume func (z *uint256.Uint) Clone() *uint256.Uint
		//   requires acc(U256(z), wildcard)
		//   ensures  acc(U256(z), wildcard) && result != nil && acc(U256(result)) && u256(result) == u256(z) && u256(z) == old(u256(z))
		if c := orig.Clone(); c == nil || c.Uint64() != v || orig.Uint64() != v {
			t.Errorf("Clone(%d) = %v", v, c)
		}
	}
}

func TestComparisonsAndUint64(t *testing.T) {
	for _, a := range smallVals {
		ua := uint256.NewUint(a)
		// assume pure func (z *uint256.Uint) IsZero() bool
		//   requires acc(U256(z), wildcard)
		//   ensures  result == (u256(z) == 0)
		if ua.IsZero() != (a == 0) {
			t.Errorf("IsZero(%d) mismatch", a)
		}
		// assume pure func (z *uint256.Uint) Uint64() uint64
		//   requires acc(U256(z), wildcard)
		//   ensures  0 <= result && (u256(z) <= 18446744073709551615 ==> result == u256(z))
		if ua.Uint64() != a {
			t.Errorf("Uint64(%d) = %d", a, ua.Uint64())
		}
		for _, b := range smallVals {
			ub := uint256.NewUint(b)
			// assume pure func (z *uint256.Uint) Eq(x *uint256.Uint) bool
			//   requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
			//   ensures  result == (u256(z) == u256(x))
			if ua.Eq(ub) != (a == b) {
				t.Errorf("Eq(%d, %d) mismatch", a, b)
			}
			// assume pure func (z *uint256.Uint) Neq(x *uint256.Uint) bool
			//   requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
			//   ensures  result == (u256(z) != u256(x))
			if ua.Neq(ub) != (a != b) {
				t.Errorf("Neq(%d, %d) mismatch", a, b)
			}
			// assume pure func (z *uint256.Uint) Lt(x *uint256.Uint) bool
			//   requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
			//   ensures  result == (u256(z) < u256(x))
			if ua.Lt(ub) != (a < b) {
				t.Errorf("Lt(%d, %d) mismatch", a, b)
			}
			// assume pure func (z *uint256.Uint) Lte(x *uint256.Uint) bool
			//   requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
			//   ensures  result == (u256(z) <= u256(x))
			if ua.Lte(ub) != (a <= b) {
				t.Errorf("Lte(%d, %d) mismatch", a, b)
			}
			// assume pure func (z *uint256.Uint) Gt(x *uint256.Uint) bool
			//   requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
			//   ensures  result == (u256(z) > u256(x))
			if ua.Gt(ub) != (a > b) {
				t.Errorf("Gt(%d, %d) mismatch", a, b)
			}
			// assume pure func (z *uint256.Uint) Gte(x *uint256.Uint) bool
			//   requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
			//   ensures  result == (u256(z) >= u256(x))
			if ua.Gte(ub) != (a >= b) {
				t.Errorf("Gte(%d, %d) mismatch", a, b)
			}
			wantCmp := 0
			if a < b {
				wantCmp = -1
			} else if a > b {
				wantCmp = 1
			}
			// assume pure func (z *uint256.Uint) Cmp(x *uint256.Uint) int
			//   requires acc(U256(z), wildcard) && acc(U256(x), wildcard)
			//   ensures  (u256(z) < u256(x) ==> result == -1) && (u256(z) == u256(x) ==> result == 0) && (u256(z) > u256(x) ==> result == 1)
			if ua.Cmp(ub) != wantCmp {
				t.Errorf("Cmp(%d, %d) = %d, want %d", a, b, ua.Cmp(ub), wantCmp)
			}
		}
	}
}

func TestMutatingArithmetic(t *testing.T) {
	maxU256 := new(uint256.Uint).SetAllOne()
	one := uint256.One()

	for _, a := range smallVals {
		ua := uint256.NewUint(a)
		dst := uint256.Zero()
		// assume func (z *uint256.Uint) Set(x *uint256.Uint) *uint256.Uint
		//   requires acc(U256(z)) && acc(U256(x), wildcard)
		//   ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && u256(z) == old(u256(x)) && (z != x ==> u256(x) == old(u256(x)))
		if r := dst.Set(ua); r != dst || dst.Uint64() != a || ua.Uint64() != a {
			t.Errorf("Set(%d) failed", a)
		}

		for _, b := range smallVals {
			ub := uint256.NewUint(b)

			z := uint256.Zero()
			// assume func (z *uint256.Uint) AddOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
			//   requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
			//   ensures  result1 == (old(u256(x)) + old(u256(y)) > 115792089237316195423570985008687907853269984665640564039457584007913129639935)
			//   ensures  !result1 ==> u256(z) == old(u256(x)) + old(u256(y))
			if r, ovf := z.AddOverflow(ua, ub); r != z || ovf || z.Uint64() != a+b || ua.Uint64() != a || ub.Uint64() != b {
				t.Errorf("AddOverflow(%d, %d) failed", a, b)
			}

			z = uint256.Zero()
			// assume func (z *uint256.Uint) SubOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
			//   requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
			//   ensures  result1 == (old(u256(x)) < old(u256(y)))
			//   ensures  !result1 ==> u256(z) == old(u256(x)) - old(u256(y))
			if r, udf := z.SubOverflow(ua, ub); r != z || udf != (a < b) || (!udf && z.Uint64() != a-b) || ua.Uint64() != a || ub.Uint64() != b {
				t.Errorf("SubOverflow(%d, %d) failed", a, b)
			}

			z = uint256.Zero()
			// assume func (z *uint256.Uint) MulOverflow(x *uint256.Uint, y *uint256.Uint) (*uint256.Uint, bool)
			//   requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  result0 == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
			//   ensures  result1 == (old(u256(x)) * old(u256(y)) > 115792089237316195423570985008687907853269984665640564039457584007913129639935)
			//   ensures  !result1 ==> u256(z) == old(u256(x)) * old(u256(y))
			if r, ovf := z.MulOverflow(ua, ub); r != z || ovf || z.Uint64() != a*b || ua.Uint64() != a || ub.Uint64() != b {
				t.Errorf("MulOverflow(%d, %d) failed", a, b)
			}

			z = uint256.Zero()
			// assume func (z *uint256.Uint) Add(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
			//   requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
			//   ensures  old(u256(x)) + old(u256(y)) <= 115792089237316195423570985008687907853269984665640564039457584007913129639935 ==> u256(z) == old(u256(x)) + old(u256(y))
			if r := z.Add(ua, ub); r != z || z.Uint64() != a+b || ua.Uint64() != a || ub.Uint64() != b {
				t.Errorf("Add(%d, %d) failed", a, b)
			}

			z = uint256.Zero()
			// assume func (z *uint256.Uint) Sub(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
			//   requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
			//   ensures  old(u256(x)) >= old(u256(y)) ==> u256(z) == old(u256(x)) - old(u256(y))
			if r := z.Sub(ua, ub); r != z || (a >= b && z.Uint64() != a-b) || ua.Uint64() != a || ub.Uint64() != b {
				t.Errorf("Sub(%d, %d) failed", a, b)
			}

			z = uint256.Zero()
			// assume func (z *uint256.Uint) Mul(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
			//   requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
			//   ensures  old(u256(x)) * old(u256(y)) <= 115792089237316195423570985008687907853269984665640564039457584007913129639935 ==> u256(z) == old(u256(x)) * old(u256(y))
			if r := z.Mul(ua, ub); r != z || z.Uint64() != a*b || ua.Uint64() != a || ub.Uint64() != b {
				t.Errorf("Mul(%d, %d) failed", a, b)
			}

			z = uint256.Zero()
			wantDiv := uint64(0)
			if b > 0 {
				wantDiv = a / b
			}
			// assume func (z *uint256.Uint) Div(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
			//   requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
			//   ensures  (old(u256(y)) == 0 ==> u256(z) == 0) && (old(u256(y)) > 0 ==> u256(z) == old(u256(x)) / old(u256(y)))
			if r := z.Div(ua, ub); r != z || z.Uint64() != wantDiv || ua.Uint64() != a || ub.Uint64() != b {
				t.Errorf("Div(%d, %d) = %d, want %d", a, b, z.Uint64(), wantDiv)
			}

			z = uint256.Zero()
			wantMod := uint64(0)
			if b > 0 {
				wantMod = a % b
			}
			// assume func (z *uint256.Uint) Mod(x *uint256.Uint, y *uint256.Uint) *uint256.Uint
			//   requires acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  result == z && acc(U256(z)) && acc(U256(x), wildcard) && acc(U256(y), wildcard)
			//   ensures  (z != x ==> u256(x) == old(u256(x))) && (z != y ==> u256(y) == old(u256(y)))
			//   ensures  (old(u256(y)) == 0 ==> u256(z) == 0) && (old(u256(y)) > 0 ==> u256(z) == old(u256(x)) % old(u256(y)))
			if r := z.Mod(ua, ub); r != z || z.Uint64() != wantMod || ua.Uint64() != a || ub.Uint64() != b {
				t.Errorf("Mod(%d, %d) = %d, want %d", a, b, z.Uint64(), wantMod)
			}
		}
	}

	// Verify 256-bit overflow boundaries trigger overflow flags on the VM.
	if _, ovf := uint256.Zero().AddOverflow(maxU256, one); !ovf {
		t.Error("AddOverflow(MaxUint256, 1) did not overflow")
	}
	if _, ovf := uint256.Zero().MulOverflow(maxU256, uint256.NewUint(2)); !ovf {
		t.Error("MulOverflow(MaxUint256, 2) did not overflow")
	}
}
