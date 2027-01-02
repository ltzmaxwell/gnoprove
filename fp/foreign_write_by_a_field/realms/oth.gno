// PKGPATH: gno.land/r/demo/oth
package oth

type B struct{ N int }

type H struct{ Do func(*B) }

// @ requires owns(b.N)
// @ ensures owns(b.N)
func put(b *B) { b.N = 9 }

// @ ensures result != nil && owns(result.Do)
func Get() *H { return &H{Do: put} }
