package rbaf

var n int = 5

// @ rule Mono: n >= old(n)

func Up() {
	if n < 100 {
		n++
	}
}
