package nopaniclengthofanilfield

type A struct{ a [3]int }

// @ nopanic
func F() bool {
	var p *A
	return -len(p.a) < 0
}
