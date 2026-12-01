// PKGPATH: gno.land/r/gnoprove/realms/chalownv

// V declares T and writes any *T it is handed, with no owned(p) owed.
package chalownv

type T struct {
	X int
}

// @ ensures p.X == 5
func Set(cur realm, p *T) {
	p.X = 5
}
