package iblank_ok

type S struct {
	a int
	_ int
}

// Go skips the blank field, so all three compares hold.
// @ ensures res == 1
func F() (res int) {
	var i any = S{1, 2}
	var j any = S{1, 3}
	if i != j || i != (S{1, 3}) {
		return 0
	}
	switch i {
	case S{1, 3}:
		return 1
	}
	return 0
}

func main() {
	println(F())
}
