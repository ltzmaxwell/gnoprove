package globalias_nest

type A struct{ n int }
type H struct{ p *A }

var ga = &A{}
var gh = &H{p: ga}

/*@
predicate Q(h *H) {
  owns(h.p) && owns(h.p.n)
}
@*/

// @ requires owns(Q(gh)) && owns(ga.n)
// @ ensures owns(ga.n)
// @ ensures res0 == 0
func Bump() int {
	// @ unfold owns(Q(gh))
	gh.p.n = 0
	ga.n = 5
	return gh.p.n
}
