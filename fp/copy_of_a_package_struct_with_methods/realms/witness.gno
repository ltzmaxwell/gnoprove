// PKGPATH: gno.land/r/demo/copyofapackagestructwithmethods
package copyofapackagestructwithmethods

type B struct{ n int }

// @ requires owns(b.n)
// @ ensures owns(b.n) && b.n == old(b.n) && result == b.n
func (b *B) Get() int { return b.n }

type S struct{ b B }

var v S

// @ requires owns(v.b.n) && v.b.n == 0
// @ ensures owns(v.b.n) && result == 7
func F(cur realm) int {
	c := v
	v.b.n = 7
	return c.b.Get()
}
