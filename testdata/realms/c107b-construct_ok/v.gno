// PKGPATH: gno.land/r/c107b/constructok
package constructok

import (
	"gno.land/p/c107b/pair"
	"gno.land/r/c107b/constructokv"
)

type Own struct{ N int }

type ownString struct{}

func (ownString) String() string { return "ok" }

// Own and /p/ literals stay allowed (§6 row 6 names only another /r/ realm);
// so do a conversion to its named basic type and a variable of its interface type.
func main() {
	o := Own{N: 1}
	p := pair.Pair{A: 2, B: 3}
	c := constructokv.Count(4)
	var s constructokv.Stringer = ownString{}
	println(o.N + p.A + p.B + int(c))
	println(s.String())
}
