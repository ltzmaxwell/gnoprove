package q253ok

type T struct{ X int }

// @ ensures res0 == 2
func F(cb func()) int {
	s := []*T{&T{X: 1}, &T{X: 2}}
	cb()
	return len(s)
}

func main() {
	println(F(func() {}))
}
