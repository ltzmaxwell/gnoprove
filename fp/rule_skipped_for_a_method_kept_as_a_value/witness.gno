// PKGPATH: gno.land/r/demo/ruleskippedforamethodkeptasavalue
package ruleskippedforamethodkeptasavalue

type Box struct{ n int }

var box = &Box{}

// @ rule auth: owns(box.n) && (cur.PkgPath() == "" || box.n == old(box.n))

// @ requires owns(box.n)
func Noop(cur realm) {}

// @ requires owns(b.n)
// @ ensures owns(b.n)
func (b *Box) set() { b.n = 5 }

func Get() func() { return box.set }
