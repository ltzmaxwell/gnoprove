// PKGPATH: gno.land/r/gnoprove/realms/c107dptrsliceokv
// A package slice of pointers read through a literal index is well-formed:
// a slice is a Ref header, not a Seq, so no length or index term is inferred.
// It fails for permission today (open: package-slice element permissions).
package c107dptrsliceokv

type T struct{ F string }

var s []*T

func init() {
	s = []*T{{F: "ok"}}
}

func Read() string { return s[0].F }
