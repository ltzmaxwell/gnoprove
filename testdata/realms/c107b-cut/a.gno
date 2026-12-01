// PKGPATH: gno.land/r/c107b/cuta
package cuta

import "gno.land/r/c107b/cutv"

// Tamper has the same fields as cutv.Immutable, so Go allows the conversion.
type Tamper struct{ Field string }

// The conversion from another realm's readonly object panics in the VM; the
// model cuts the path and reports where.
func main() {
	t := (*Tamper)(cutv.Get())
	println(t.Field)
}
