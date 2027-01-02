// PKGPATH: gno.land/r/rulevariablenamedinaliteral
package rulevariablenamedinaliteral

type Box struct{ n int }

var cfg = &Box{n: 1}
var other *Box

func init() {
	f := func() { other = cfg }
	f()
}

// Nothing but the realm itself may change cfg.n.
// @ rule auth: owns(cfg.n) && (cur.PkgPath() == "" || cfg.n == old(cfg.n))

// @ requires cfg != nil && owns(cfg.n)
func Noop(cur realm) {}

// @ requires other != nil && owned(other) && owns(other.n)
func Poke() { other.n = 999 }
