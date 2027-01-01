// PKGPATH: gno.land/p/demo/svwtc
package svwtc

type T struct{ n int }

var def = &T{}

// @ requires acc(p.n)
// @ ensures acc(p.n) && p.n == 5
func (t *T) fill(p *T) { p.n = 5 }

// @ ensures result == 5
func F() int {
	p := &T{}
	def.fill(p)
	return p.n
}
