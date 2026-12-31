// PKGPATH: gno.land/r/demo/callbackruleofamethodcalledbyinterface
package callbackruleofamethodcalledbyinterface

/*@
contract Cb(x int) int
  requires x >= 0
  ensures  result >= 0
@*/

type A interface{ ap(f func(x int) int) int }

type H struct{}

// @ requires f is Cb
// @ ensures result >= 0
func (H) ap(f func(x int) int) int { return f(1) }

func bad(x int) int { return -5 }

func F(x int) int { var a A = H{}; return a.ap(bad) }
