package ptrconv_ok

type A struct{ n int }
type B struct{ n int }

// @ nopanic
func F() int {
	pa := &A{}
	var x any = (*B)(pa)
	_ = x.(*B)
	return 1
}

func main() { println(F()) }
