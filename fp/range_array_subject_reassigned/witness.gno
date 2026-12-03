package p

// @ requires acc(a) && acc(b)
// @ requires len(*a) == 2 && len(*b) == 2
// @ ensures result == 10
func Reassign(a *[2]int, b *[2]int) (result int) {
	(*a)[0], (*a)[1] = 1, 1
	(*b)[0], (*b)[1] = 10, 10
	// @raw invariant i == 2 ==> result_g == 10
	// @raw invariant acc(a.ptr_Str) && acc(b.ptr_Str) && |b.ptr_Str| == 2 && |a.ptr_Str| == 2 && i <= 2 && b.ptr_Str[1] == 10 && a.ptr_Str[0] == 1 && a.ptr_Str[1] == 1 && |a.ptr_Str| == 2
	// @raw invariant (i == 0 ==> a_l == a) && (i >= 1 ==> a_l == b)
	for i, v := range a {
		_ = i
		a = b
		result = v
	}
	return
}

