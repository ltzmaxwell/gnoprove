package tmptyok

import "x/lib"

// Only pure-value temporaries are unknown to the forget.
// @ ensures res0 == 5
func F() int {
	v := 5
	g := func() (int, string) {
		lib.Nop()
		return 0, ""
	}
	a, s := g()
	if a == 0 && s == "" {
		return v
	}
	return v
}
