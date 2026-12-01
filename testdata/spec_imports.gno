package specimports

import "strings"

// A contract names an imported function as the code does.
// @ ensures res0 == strings.Contains(s, "x")
func hasX(s string) bool {
	return strings.Contains(s, "x")
}

// @ ensures res0 == a + b + c
// @ ensures len(res0) == len(a) + len(b) + len(c)
func join3(a string, b string, c string) string {
	return a + b + c
}

// @ ensures strings.HasPrefix(res0, a + b)
func prefixed(a string, b string, c string) string {
	return a + b + c
}
