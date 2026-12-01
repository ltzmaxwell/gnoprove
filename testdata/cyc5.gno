package cyc5

import "x/cyc"

// A self-referring type through a slice, behind a contract-less foreign call.
// @ ensures result == 1
func W() int {
	n3 := &cyc.K{V: 1}
	n2 := &cyc.K{Kids: []*cyc.K{n3}}
	n1 := &cyc.K{Kids: []*cyc.K{n2}}
	t := &cyc.K{Kids: []*cyc.K{n1}}
	cyc.SetKids(t)
	return n3.V
}
