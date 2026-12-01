package iblankany

type S struct {
	a int
	_ int
}

// @ ensures res == 0
func F() (res int) {
	var i any = S{1, 2}
	var j any = S{1, 3}
	if i == j {
		return 1
	}
	return 0
}

func main() {
	println(F())
}
