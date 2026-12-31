package addressofapartofanamedstring

type S string

// F writes through the address of x, which began as a part of s.
// @ requires len(s) > 1
// @ ensures result == 1
func F(s S) int {
	x := s[0:2]
	p := &x
	*p = "zz"
	if _, ok := any(x).(S); ok {
		return 1
	}
	return 0
}
