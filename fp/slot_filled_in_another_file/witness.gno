package sfaf

/*@
contract C() int
  ensures result == 5
@*/

// @ slot C
var h func() int

// @ ensures result == 5
func F() int {
	if h == nil {
		return 5
	}
	return h()
}
