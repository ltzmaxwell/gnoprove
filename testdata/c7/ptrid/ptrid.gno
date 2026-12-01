package ptrid

type A struct{ n int }
type B struct{ n int }

// VM: the same pointer, so true.
// @ ensures res0 == false
func F() bool {
	pa := &A{}
	var x any = (*B)(pa)
	return x.(*B) == (*B)(pa)
}

// @ ensures res0 == false
func G() bool {
	pa := &A{}
	var x any = (*B)(pa)
	pb := x.(*B)
	return (*A)(pb) == pa
}

func main() { println(F(), G()) }
