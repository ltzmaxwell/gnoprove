package callbackruleoverstringsmeetsalistofnumbers

/*@
contract C(a int) int
  ensures forall s string :: {len(s)} len(s) == 1 ==> s[0] <= 255 || result == 5
@*/

// @ requires f is C
// @ ensures result == 5
func B(f func(int) int) int {
	n := f(3)
	xs := []int{300}
	// @ assert len(view(xs)) == 1
	_ = xs
	return n
}
