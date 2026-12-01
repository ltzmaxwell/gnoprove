package iblanksw

type S struct {
	a int
	_ int
}

// @ ensures res == 0
func F() (res int) {
	var i any = S{1, 2}
	switch i {
	case S{1, 3}:
		return 1
	}
	return 0
}

func main() {
	println(F())
}
