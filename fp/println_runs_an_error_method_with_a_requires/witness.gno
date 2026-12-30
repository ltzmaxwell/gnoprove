package printlnrunsanerrormethodwitharequires

// @ invariant total >= 0
var total int

type E struct{ n int }

// @ requires e.n >= 0
func (e E) Error() string {
	total = e.n
	return "e"
}

// @ ensures result >= 0
func F() int {
	println(E{-5})
	return total
}
