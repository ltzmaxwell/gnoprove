// PKGPATH: gno.land/r/demo/sbtr188
package sbtr188

/*@
contract Quiet()
  requires true
  ensures  true
@*/

// @ invariant total == 0
var total int

// @ slot Quiet
var hook func()

func five() { total = 5 }

// @ ensures result == 0
func Show() int {
	hook = five
	if hook == nil {
		return 0
	}
	hook()
	n := total
	total = 0
	return n
}
