package demo

// Three shapes that used to be refused or, worse, quietly mistranslated.

// Go assigns simultaneously, so this is a swap. Translated in sequence it
// would leave both holding b.
// @ requires -9223372036854775808 <= b - a && b - a <= 9223372036854775807
// @ ensures res == b - a
func swap(a int, b int) (res int) {
	a, b = b, a
	return a - b
}

// []byte(s) copies, so the bytes are fresh memory that is wholly ours.
// @ ensures acc(res)
// @raw ensures res.slice_len == |s| && res.slice_cap == |s|
// @raw ensures forall k: Int :: 0 <= k && k < |s| ==> acc(aloc(res.slice_arr, res.slice_off + k).elem_Int)
// @raw ensures forall k: Int :: 0 <= k && k < |s| ==> aloc(res.slice_arr, res.slice_off + k).elem_Int == s[k]
func bytes(s string) (res []byte) { return []byte(s) }

// string(b) reads the slice as the sequence it already is.
// @ requires acc(b, 1/2)
// @raw requires forall k: Int :: 0 <= k && k < b.slice_len ==> acc(aloc(b.slice_arr, b.slice_off + k).elem_Int, 1/2)
// @ ensures  acc(b, 1/2)
// @raw ensures  forall k: Int :: 0 <= k && k < b.slice_len ==> acc(aloc(b.slice_arr, b.slice_off + k).elem_Int, 1/2)
// @raw ensures  res == viewInt(b)
func text(b []byte) (res string) { return string(b) }

// A call in the condition runs on every turn, so the loop runs on true and
// carries its test at the top of the body.
// @ requires n >= 0
// @ ensures  res >= 0
func upTo(n int) (res int) {
	res = 0
	// @ invariant i <= n && res <= i
	// @ invariant 0 <= i && res >= 0
	for i := 0; i < bound(n); i = i + 1 {
		res = res + 1
	}
	return res
}

// @ ensures res == n
func bound(n int) (res int) { return n }
