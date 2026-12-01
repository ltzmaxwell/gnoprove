package mapblank_ok

type S struct {
	a int
	_ int
}

// VM: blank field skipped in the map key, so the lookup finds 7.
// @ ensures res0 == 7
func F() int {
	m := make(map[S]int)
	m[S{1, 2}] = 7
	return m[S{1, 3}]
}

// @ ensures res0 == 1
func G() int {
	m := make(map[S]int)
	m[S{1, 2}] = 7
	m[S{1, 3}] = 8
	return len(m)
}

func main() { println(F(), G()) }
