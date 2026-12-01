// PKGPATH: gno.land/r/c108/okimportr
package okimportr

import "gno.land/p/demo/tests/v0"

// Read only reads the object V hands it: no write, so no stamp check fails.
// @ requires reads(p.Field)
func Read(p *tests.TestRealmObject2) string { return p.Field }
