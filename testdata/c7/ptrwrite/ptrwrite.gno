package ptrwrite

type A struct{ n int }
type B struct{ n int }

// VM: y aliases pa, so pa.n is 5 (review a6b). Fails here: a converted
// pointer's fields are named per struct (A_n vs B_n), so no write-through.
// @ ensures res0 == 5
func W() int {
	pa := &A{}
	var x any = (*B)(pa)
	y := x.(*B)
	y.n = 5
	return pa.n
}
