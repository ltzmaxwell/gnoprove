package sr_map

// A self-referring type through a map value.
type N struct {
	m   map[string]*N
	val int
}

// @ ensures res0 == 0
func F(f func(*N)) int {
	n3 := &N{}
	n2 := &N{m: map[string]*N{"a": n3}}
	n := &N{m: map[string]*N{"a": n2}}
	f(n) // e.g. n.m["a"].m["a"].val = 7
	return n.m["a"].m["a"].val
}
