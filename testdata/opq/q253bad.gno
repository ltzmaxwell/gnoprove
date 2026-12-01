package q253bad

type T struct{ B bool }

// @ requires acc(t.B) && t.B == true
// @ ensures res0 == true
func F(t *T, cb func()) bool {
	s := []*T{t}
	cb()
	return s[0].B
}

func main() {
	t := &T{B: true}
	if F(t, func() { t.B = false }) {
		println(1)
	} else {
		println(0)
	}
}
