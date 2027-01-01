package ruleoverstringsmeetsalistofnumbers

// Every byte of a string is at most 255, so the demand holds for any x.
// @ requires forall s string :: {len(s)} len(s) == 1 ==> s[0] <= 255 || x == 5
// @ ensures result == 5
func B(x int) int {
	xs := []int{300}
	// @ assert len(view(xs)) == 1
	_ = xs
	return x
}
