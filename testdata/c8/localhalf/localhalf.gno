// PKGPATH: gno.land/r/demo/localhalf
// A local that got the rule's object out of a parameter writes it halfway, as
// the parameter itself would.
package localhalf

type C struct{ n int }

// @ invariant acc(c.n) && c.n == 0
var c = &C{}

// @ ensures result == 0
func Total() int { return c.n }

type S struct{ p *C }

func Mk() S { return S{c} }

// @ requires owned(s.p) && s.p == c
func (s S) Run(ok bool) {
	q := s.p
	q.n = 5
	if !ok {
		panic("no")
	}
	q.n = 0
}
