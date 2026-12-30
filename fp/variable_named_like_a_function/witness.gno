package variablenamedlikeafunction

/*@
contract One() int
  ensures result == 1
@*/

// @ requires f is One
// @ ensures result == 1
func call(f func() int) int { return f() }

// @ ensures result == 1
func one() int { return 1 }

func bad() int { return 2 }

// F hands bad to call; the variable has the name of another function.
// @ ensures result == 1
func F() int {
	one := bad
	return call(one)
}
