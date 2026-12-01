// PKGPATH: gno.land/r/t287a/readonly
package readonly

import "gno.land/p/demo/tests/v0"

func F() { tests.SomeValue2.Field = "modified" }

func main() { F() }

// Error:
// cannot directly modify readonly tainted object (use a method or crossing function): (const (ref(gno.land/p/demo/tests/v0) package{})).SomeValue2.Field
