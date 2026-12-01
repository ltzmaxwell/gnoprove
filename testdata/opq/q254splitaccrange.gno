package q254splitaccrange

// @raw requires acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/4)
// @raw requires (forall q: Int :: 0 <= q && q < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + q).elem_Int))
// @ ensures res0 == 1
func F(s []int, cb func()) int {
	// @raw invariant acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/4)
	// @raw invariant forall q: Int :: 0 <= q && q < s.slice_len ==>
	// @raw   acc
	// @raw   (aloc(s.slice_arr, s.slice_off + q).elem_Int)
	for _, v := range s {
		_ = v
		cb()
	}
	return len(s)
}

func main() {
	s := []int{1, 2}
	println(F(s, func() { s[0] = 5 }))
}
