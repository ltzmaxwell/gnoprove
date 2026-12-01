package demo

// Slices are headers over a backing array, so two slices can alias. The
// specifications below say which elements a function may touch.

// @ requires acc(s, 1/2)
// @ requires len(s) >= 2
// @ requires acc(s[0])
// @ requires acc(s[1])
// @ ensures  acc(s, 1/2)
// @ ensures  acc(s[0])
// @ ensures  acc(s[1])
// @ ensures  s[0] == old(s[1])
// @ ensures  s[1] == old(s[0])
func swapFirstTwo(s []int) {
	a := s[0]
	s[0] = s[1]
	s[1] = a
}

// @ requires acc(s, 1/2)
// @ requires len(s) >= 1
// @ ensures  acc(s, 1/2)
// @ ensures  acc(res)
// @raw ensures  res.slice_arr == s.slice_arr
// @raw ensures  res.slice_off == s.slice_off + 1
// @ ensures  len(res) == len(s) - 1
func tail(s []int) (res []int) {
	return s[1:]
}

// @ requires n >= 0
// @ ensures  acc(res)
// @raw ensures  res.slice_len == n && res.slice_off == 0
// @raw ensures  forall i: Int :: { aloc(res.slice_arr, i) } 0 <= i && i < n ==> acc(aloc(res.slice_arr, i).elem_Int)
func zeros(n int) (res []int) {
	return make([]int, n)
}

// The ghost view in use, without a loop: a specification can talk about the
// contents of a slice as a sequence, which is what quantifiers need.
// @ requires acc(s, 1/2)
// @ requires len(s) >= 2
// @raw requires forall k: Int :: 0 <= k && k < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + k).elem_Int)
// @raw requires -9223372036854775808 <= viewInt(s)[0] + viewInt(s)[1] && viewInt(s)[0] + viewInt(s)[1] <= 9223372036854775807
// @ ensures  acc(s, 1/2)
// @raw ensures  forall k: Int :: 0 <= k && k < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + k).elem_Int)
// @raw ensures  s.slice_len >= 2 && |viewInt(s)| >= 2
// @raw ensures  res == viewInt(s)[0] + viewInt(s)[1]
func firstTwo(s []int) (res int) {
	return s[0] + s[1]
}

// `[]T(nil)` is Gno's way of writing a fresh empty slice to append into.
// A nil slice has length and capacity zero, which is the header a
// declared slice gets.
// @ ensures accAll(res) && len(res) == 0
func emptyFromNil() (res []int) {
	return []int(nil)
}
