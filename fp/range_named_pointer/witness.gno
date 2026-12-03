package q

// @ requires acc(p)
// @ requires len(*p) == 3
// @ ensures result == 9
func Deref(p *[3]int) (result int) {
	(*p)[0], (*p)[1], (*p)[2] = 1, 2, 3
	// @raw invariant acc(p.ptr_Str) && |p.ptr_Str| == 3
	// @raw invariant i >= 1 ==> p.ptr_Str[2] == 9
	// @raw invariant i == 3 ==> result_g == 9
	for i, v := range *p {
		if i == 0 {
			(*p)[2] = 9
		}
		result = v
	}
	return
}
