package ptrconv

type A struct{ n int }
type B struct{ n int }

// @ nopanic
func F() int {
	pa := &A{}
	var x any = (*B)(pa)
	_ = x.(*A)
	return 1
}

func main() { println(F()) }
