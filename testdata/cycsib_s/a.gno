package cycsib_s

// A self-referring type through a slice, behind a sibling-file call.
// @ ensures result == 1
func W() int {
	n3 := &T{V: 1}
	n2 := &T{Kids: []*T{n3}}
	n1 := &T{Kids: []*T{n2}}
	t := &T{Kids: []*T{n1}}
	Set(t)
	return n3.V
}
