package callbackpromiseaboutthereceiver

/*@
contract Pos() int
  ensures result > 0
@*/

type Q func() int

// @ requires q is Pos
// @ ensures result > 0
func (q Q) get() int { return q() }

func neg() int { return -1 }

// @ ensures result > 0
func F() int { return Q(neg).get() }
