// PKGPATH: gno.land/r/demo/localwritestherulesobjecthalfway
package localwritestherulesobjecthalfway

type C struct{ n int }

// @ invariant acc(c.n) && c.n == 0
var c = &C{}

var on = true

func mid() {
	if on {
		panic("x")
	}
}

// @ ensures result == 0
func Total() int { return c.n }

type S struct{ p *C }

// @ requires owned(s.p) && s.p == c
func (s S) Run() {
	p := s.p
	p.n = 5
	mid()
	p.n = 0
}

type R interface{ Run() }

func Do(cur realm, run func(R)) { run(S{c}) }
