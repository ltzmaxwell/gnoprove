package demo

// The same loop specified over raw heap locations instead of the ghost view.
// Viper infers triggers here; an explicit one is impossible because it would
// contain a heap read.

// @raw requires acc(a.slice_arr, 1/2) && acc(a.slice_off, 1/2) && acc(a.slice_len, 1/2) && acc(a.slice_cap, 1/2)
// @raw requires forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
// @raw ensures  acc(a.slice_arr, 1/2) && acc(a.slice_off, 1/2) && acc(a.slice_len, 1/2) && acc(a.slice_cap, 1/2)
// @raw ensures  forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
// @raw ensures  forall k: Int :: 0 <= k && k < a.slice_len ==>
// @raw aloc(a.slice_arr, a.slice_off + k).elem_Int == old(aloc(a.slice_arr, a.slice_off + k).elem_Int) + n
func addToEach(a []int, n int) {
	// @raw invariant acc(a.slice_arr, 1/2) && acc(a.slice_off, 1/2) && acc(a.slice_len, 1/2) && acc(a.slice_cap, 1/2)
	// @raw invariant 0 <= i && i <= a.slice_len
	// @raw invariant forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
	// @raw invariant forall k: Int :: 0 <= k && k < i ==>
	// @raw aloc(a.slice_arr, a.slice_off + k).elem_Int == old(aloc(a.slice_arr, a.slice_off + k).elem_Int) + n
	// @raw invariant forall k: Int :: i <= k && k < a.slice_len ==>
	// @raw aloc(a.slice_arr, a.slice_off + k).elem_Int == old(aloc(a.slice_arr, a.slice_off + k).elem_Int)
	for i := 0; i < len(a); i++ {
		a[i] = a[i] + n
	}
}
