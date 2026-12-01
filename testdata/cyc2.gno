package cyc2

// A self-referring type through a map value, behind a function-value call.
type T struct {
	Next map[string]*T
	V    int
}

// @ ensures result == 1
func W(cb func(*T)) int {
	n3 := &T{V: 1}
	n2 := &T{Next: map[string]*T{"a": n3}}
	n1 := &T{Next: map[string]*T{"a": n2}}
	t := &T{Next: map[string]*T{"a": n1}}
	cb(t) // e.g. t.Next["a"].Next["a"].Next["a"].V = 99
	return n3.V
}
