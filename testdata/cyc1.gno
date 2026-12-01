package cyc1

// A self-referring type through a slice, behind a function-value call.
type T struct {
	Kids []*T
	V    int
}

// @ ensures result == 1
func W(cb func(*T)) int {
	n3 := &T{V: 1}
	n2 := &T{Kids: []*T{n3}}
	n1 := &T{Kids: []*T{n2}}
	t := &T{Kids: []*T{n1}}
	cb(t) // e.g. t.Kids[0].Kids[0].Kids[0].V = 99
	return n3.V
}
