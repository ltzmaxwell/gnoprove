package sr_tree

// A binary tree, self-referring through either child.
type T struct {
	l, r *T
	val  int
}

// @ ensures res0 == 0
func F(f func(*T)) int {
	t := &T{l: &T{l: &T{}}}
	f(t) // e.g. t.l.l.val = 7
	return t.l.l.val
}
