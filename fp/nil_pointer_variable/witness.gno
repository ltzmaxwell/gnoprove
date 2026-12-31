// PKGPATH: gno.land/r/x/nilp
package nilp

type N struct{ V int }

var g *N

// @ requires n != nil
// @ preserves owns(n.V)
func read(n *N) int { return n.V }

// @ ensures result == false
func IsNil(cur realm) bool {
	if false {
		_ = read(g)
	}
	return g == nil
}

func Set() { g = &N{V: 1} }
