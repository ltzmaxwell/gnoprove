package predgiven


/*@
contract Q()
  ensures true

predicate P(x *T) { owns(x.N) && x.N == 0 }
@*/

type T struct{ N int }

var kept *T

func Get() *T { return kept }

// @ requires f is Q
// @ ensures result == 0
func F(f func()) int {
	x := &T{}
	kept = x
	// @ fold P(x)
	f()
	// @ unfold P(x)
	return x.N
}
