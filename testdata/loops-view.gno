package demo

// The proof that defeated Z3 4.16.0: a loop whose effect on every element is
// stated through the ghost view. Kept out of run.sh because it does not
// finish; used to test whether a different prover or prover options help.

// @raw requires acc(a.slice_arr, 1/2) && acc(a.slice_off, 1/2) && acc(a.slice_len, 1/2) && acc(a.slice_cap, 1/2)
// @raw requires forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
// @raw ensures  acc(a.slice_arr, 1/2) && acc(a.slice_off, 1/2) && acc(a.slice_len, 1/2) && acc(a.slice_cap, 1/2)
// @raw ensures  forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
// @ ensures  len(view(a)) == len(old(view(a)))
// @ ensures  forall k int :: { view(a)[k] } 0 <= k && k < len(view(a)) ==>
// @ view(a)[k] == old(view(a))[k] + n
func addToEach(a []int, n int) {
	// @raw invariant acc(a.slice_arr, 1/2) && acc(a.slice_off, 1/2) && acc(a.slice_len, 1/2) && acc(a.slice_cap, 1/2)
	// @raw invariant 0 <= i && i <= a.slice_len
	// @raw invariant forall k: Int :: 0 <= k && k < a.slice_len ==> acc(aloc(a.slice_arr, a.slice_off + k).elem_Int)
	// @ invariant len(view(a)) == len(old(view(a)))
	// @ invariant forall k int :: { view(a)[k] } 0 <= k && k < i ==>
	// @ view(a)[k] == old(view(a))[k] + n
	// @ invariant forall k int :: { view(a)[k] } i <= k && k < len(view(a)) ==>
	// @ view(a)[k] == old(view(a))[k]
	for i := 0; i < len(a); i++ {
		// @ assert view(a)[i] == old(view(a))[i]
		a[i] = a[i] + n
		// @ assert view(a)[i] == old(view(a))[i] + n
		// @ assert forall k int :: { view(a)[k] } 0 <= k && k < i ==> view(a)[k] == old(view(a))[k] + n
	}
}
