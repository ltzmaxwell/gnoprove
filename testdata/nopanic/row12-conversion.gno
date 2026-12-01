// PKGPATH: gno.land/r/t287c/cut
package cut

import "gno.land/p/demo/tests/v0"

// @ nopanic
func F(p *tests.TestRealmObject2) *tests.TestRealmObject2 {
	return (*tests.TestRealmObject2)(p)
}

func main() { F(&tests.TestRealmObject2{}) }
