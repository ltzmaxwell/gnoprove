package p

type State struct{ n int }

var st = &State{}

/*@
assume func helper(x int) int
  ensures result == x + 1
@*/

// @ requires st != nil && acc(st.n)
// @ ensures st != nil && acc(st.n) && st.n == old(st.n)
func Outer(x int) int {
	return helper(x)
}
