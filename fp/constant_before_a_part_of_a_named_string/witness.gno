package constantbeforeapartofanamedstring

type S string

// F says "z" + s[0:1] is an S.
// @ requires len(s) > 1
// @ ensures result == 1
func F(s S) int {
	if _, ok := any("z" + s[0:1]).(S); ok {
		return 1
	}
	return 0
}
