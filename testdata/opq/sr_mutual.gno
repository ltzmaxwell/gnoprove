package sr_mutual

// Two types that refer to each other.
type A struct {
	b   *B
	val int
}

type B struct {
	a   *A
	val int
}

// @ ensures res0 == 0
func F(f func(*A)) int {
	a3 := &A{}
	b := &B{a: a3}
	a := &A{b: b}
	f(a) // e.g. a.b.a.val = 7
	return a.b.a.val
}
