// PKGPATH: gno.land/r/demo/oth
package oth

type B struct{ N int }

// @ requires owns(b.N)
// @ ensures owns(b.N)
func put(b *B) { b.N = 9 }

func Handler() func(*B) { return put }
