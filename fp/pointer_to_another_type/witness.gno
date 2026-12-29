package ptat

type my int

// @ ensures result
func F() bool {
	x := 0
	y := (*my)(&x)
	*y = 3
	return any(x) == any(3)
}
