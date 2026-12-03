package sr_value

// A private local the opaque call never sees: its permission is readable
// after the call, so only the type-wide N_val forget can disturb its value.
type N struct {
	next *N
	val  int
}

// @ ensures res0 == 7
func F(f func(*N)) int {
	n := &N{next: &N{}}
	m := &N{val: 7}
	f(n) // triggers the wide N forget; m is not reachable from n
	return m.val
}
