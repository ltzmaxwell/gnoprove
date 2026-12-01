package blank_ok

type S struct {
	a int
	_ int
}

// @ nopanic
func F() int {
	x := S{1, 2}
	y := S{1, 3}
	if x != y {
		panic("blank ignored")
	}
	return 1
}

func main() { println(F()) }
