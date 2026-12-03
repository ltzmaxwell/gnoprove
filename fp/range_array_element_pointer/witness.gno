package s

type E struct {
	p *int
	n int
}

// VM: 9 (write through an element's pointer is seen). Claim 3.
// @ requires acc(x) && acc(y) && acc(z)
// @ requires *z == 3
// @ ensures result == 3
func PtrElem(x, y, z *int) (result int) {
	a := [3]E{{p: x}, {p: y}, {p: z}}
	// @raw invariant acc(x.ptr_Int) && acc(y.ptr_Int) && acc(z.ptr_Int)
	// @raw invariant i == 3 ==> result_g == 3
	for i, e := range a {
		if i == 0 {
			*a[2].p = 9
		}
		result = *e.p
	}
	return
}
