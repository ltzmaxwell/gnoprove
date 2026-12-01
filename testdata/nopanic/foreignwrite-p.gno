// PKGPATH: gno.land/p/t287c/f2
package f2

import "gno.land/p/demo/tests/v0"

// @ nopanic
func F(p *tests.TestRealmObject2) { p.Field = "x" }

func main() { F(&tests.TestRealmObject2{}) }
