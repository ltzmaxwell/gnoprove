package nopanicprintlnofanamedpointer

type T struct{ x int }

// @ nopanic
func (t T) String() string { return "T" }

type P *T

// @ nopanic
func F() int {
	p := P(&T{1})
	println(p)
	return 1
}
