// PKGPATH: gno.land/p/whowrites/box
package box

type Box struct{ V int }
type Holder struct{ B *Box }

func (b *Box) Set1() { b.V = 2 }

var G = &Box{V: 1}

func Get() *Box         { return G }
func SetV(b *Box)       { b.V = 2 }
func SetH(h Holder)     { h.B.V = 2 }
func SetHP(h *Holder)   { h.B.V = 2 }
func SetAll(s []*Box)   { for _, b := range s { b.V = 2 } }
func SetAny(i any)      { i.(*Box).V = 2 }
func Run(f func())      { f() }
func Put(h *Holder)     { h.B = G }
func Read(b *Box) int   { return b.V }
