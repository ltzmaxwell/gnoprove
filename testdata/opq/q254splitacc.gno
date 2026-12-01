package q254splitacc

// @raw requires acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/4)
// @raw requires (forall q: Int :: 0 <= q && q < s.slice_len ==> acc(aloc(s.slice_arr, s.slice_off + q).elem_Int))
// @ requires 0 <= n
// @ ensures res0 == 1
func F(s []int, cb func(), n int) int {
	i := 0
	// @raw invariant 0 <= i && i <= n
	// @raw invariant acc(s.slice_arr, 1/4) && acc(s.slice_off, 1/4) && acc(s.slice_len, 1/4) && acc(s.slice_cap, 1/4)
	// @raw invariant forall q: Int :: 0 <= q && q < s.slice_len ==>
	// @raw   acc
	// @raw   (aloc(s.slice_arr, s.slice_off + q).elem_Int)
	for i < n {
		cb()
		i++
	}
	return s[0]
}

func main() {
	s := []int{1, 2}
	println(F(s, func() { s[0] = 5 }, 1))
}
