package blank_mapkey

type S struct {
	a int
	_ int
}

// VM: the keys differ only in `_`, so they are one key and len is 1.
// @ ensures res == 2
func F() (res int) {
	m := make(map[any]int)
	m[S{1, 2}] = 1
	m[S{1, 3}] = 2
	return len(m)
}
