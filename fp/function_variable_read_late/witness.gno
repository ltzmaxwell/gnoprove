// PKGPATH: gno.land/r/demo/latehook
package latehook

/*@
contract One() int
  ensures result == 1
@*/
// @ slot One
var hook func() int
// @ ensures result == 1
func one() int { return 1 }
// @ ensures hook != nil && result == 1
func put() int { hook = one; return 1 }
// @ ensures result == (f == nil)
func isNil(f func() int, k int) bool { return f == nil }
// @ ensures !result
func T1() bool { hook = nil; return isNil(hook, put()) }
