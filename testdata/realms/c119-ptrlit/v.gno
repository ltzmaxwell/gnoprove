// PKGPATH: gno.land/r/gnoprove/realms/c119ptrlit
// The zrealm_crossrealm30d shape: a pointer package variable set to a
// literal in init, then a method call on it in main.
package c119ptrlit

type StructB struct{ n int }

// @ requires owns(b.n)
// @ ensures owns(b.n)
func (b *StructB) Set(a, v int) { b.n = a + v }

var sb *StructB

func init() {
	sb = &StructB{}
}

func main(cur realm) {
	sb.Set(cross(), 1)
}

func cross() int { return 0 }
