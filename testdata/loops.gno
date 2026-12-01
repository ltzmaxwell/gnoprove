package demo

// Loops are where the user has to write something the translator cannot work
// out: the invariant. `// @ invariant` lines attach to the loop below them.

// @ requires n >= 0
// @ requires n <= 3037000499
// @ ensures  res == n * (n + 1) / 2
func triangular(n int) (res int) {
	res = 0
	// @ invariant 0 <= i && i <= n + 1
	// @ invariant res == (i - 1) * i / 2
	for i := 1; i <= n; i++ {
		res = res + i
	}
	return res
}

// What a loop over a slice can and cannot say today.
//
// The permissions and the index bound verify. Saying what the loop DID to
// every element -- `viewInt(a)[k] == old(viewInt(a))[k] + n` -- is expressible
// with the ghost view (and only with it: Viper forbids heap reads in a
// trigger), but it does not go through: Z3 ran for 1h54m on it and then
// crashed. See docs/design.md; that wall, not expressiveness, is what limits
// loop specifications over slices right now.
// @ requires acc(a, 1/2)
// @raw requires forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
// @ ensures  acc(a, 1/2)
// @raw ensures  forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
func addToEach(a []int, n int) {
	// @ invariant acc(a, 1/2)
	// @ invariant 0 <= i && i <= len(a)
	// @raw invariant forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
	for i := 0; i < len(a); i++ {
		a[i] = a[i] + n
	}
}

// A range loop over an array, desugared to an index loop.
// @raw requires |a| == 4
// @ ensures  res >= 0
func countPositive(a [4]int) (res int) {
	res = 0
	// @ invariant 0 <= i_range && i_range <= 4
	// @ invariant res <= i_range
	// @ invariant res >= 0
	for _, v := range a {
		if v > 0 {
			res = res + 1
		}
	}
	return res
}
