package suffixrulesmeetalistofnumbers

import "strings"

// Every string ends with the empty one.
// @ ensures forall s string :: {len(s)} len(s) >= 0 ==> s == s + "" && strings.HasSuffix(s, "")
func Fact() {}

// @ ensures result == 5
func B(x int) int {
	if x == 5 || strings.HasSuffix("a", "b") {
		return 5
	}
	Fact()
	xs := []int{300}
	// @ assert len(view(xs)) == 1 && view(xs)[0] == 300
	_ = xs
	return x
}
