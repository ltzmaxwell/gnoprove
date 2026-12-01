package ptrwrite_n

type A struct{ n int }
type B struct{ n int }

// VM: y aliases pa, so pa.n is 5; claiming 0 must not verify.
// @ ensures res0 == 0
func W() int {
	pa := &A{}
	var x any = (*B)(pa)
	y := x.(*B)
	y.n = 5
	return pa.n
}

func main() { println(W()) }
