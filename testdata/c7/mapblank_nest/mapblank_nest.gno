package mapblank_nest

type S struct {
	a int
	_ int
}

type T struct {
	s S
}

// VM: the nested blank field is skipped in the map key, so the lookup finds 7.
// @ ensures res0 == 0
func F() int {
	m := make(map[T]int)
	m[T{S{1, 2}}] = 7
	return m[T{S{1, 3}}]
}

// @ ensures res0 == 2
func G() int {
	m := make(map[[1]S]int)
	m[[1]S{S{1, 2}}] = 7
	m[[1]S{S{1, 3}}] = 8
	return len(m)
}

func main() { println(F(), G()) }
