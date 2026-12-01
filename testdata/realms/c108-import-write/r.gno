// PKGPATH: gno.land/r/c108/importr
package importr

import "gno.land/p/demo/tests/v0"

// Set writes the object V hands it: V s stamp is not R s, so it must panic.
func Set(p *tests.TestRealmObject2, s string) { p.Field = s }

// Read only reads the object: no write, no failure.
func Read(p *tests.TestRealmObject2) string { return p.Field }
