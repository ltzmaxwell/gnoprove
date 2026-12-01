package cyc6

import "x/cyc"

// A self-referring type through a map value, behind a contract-less foreign call.
// @ ensures result == 1
func W() int {
	n3 := &cyc.M{V: 1}
	n2 := &cyc.M{Next: map[string]*cyc.M{"a": n3}}
	n1 := &cyc.M{Next: map[string]*cyc.M{"a": n2}}
	t := &cyc.M{Next: map[string]*cyc.M{"a": n1}}
	cyc.SetNext(t)
	return n3.V
}
