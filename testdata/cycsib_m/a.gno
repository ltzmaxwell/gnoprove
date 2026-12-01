package cycsib_m

// A self-referring type through a map value, behind a sibling-file call.
// @ ensures result == 1
func W() int {
	n3 := &T{V: 1}
	n2 := &T{Next: map[string]*T{"a": n3}}
	n1 := &T{Next: map[string]*T{"a": n2}}
	t := &T{Next: map[string]*T{"a": n1}}
	Set(t)
	return n3.V
}
