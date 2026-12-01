package blank_ifield_ok

type S struct {
	a int
	_ int
}
type O struct{ x any }

// @ ensures res == 1
func F() (res int) {
	a := O{S{1, 2}}
	b := O{S{1, 3}}
	if a == b {
		return 1
	}
	return 0
}
