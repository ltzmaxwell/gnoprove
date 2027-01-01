package prefixrulesmeetalistofnumbers

import "strings"

// @ ensures result == 5
func B(x int) int {
	if x == 5 || strings.HasPrefix("a", "b") {
		return 5
	}
	// Every string begins with the empty one: true in Go, and proved here.
	// @ assert forall s string :: {len(s)} len(s) >= 0 ==> s == "" + s && strings.HasPrefix(s, "")
	xs := []int{300}
	// @ assert len(view(xs)) == 1 && view(xs)[0] == 300
	_ = xs
	return x
}
