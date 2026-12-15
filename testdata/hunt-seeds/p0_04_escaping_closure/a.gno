package a

// @ invariant n >= 0
var n int

func Hook() func() {
	return func() {
		n = -1
	}
}

// @ ensures result >= 0
func Read() int {
	return n
}
