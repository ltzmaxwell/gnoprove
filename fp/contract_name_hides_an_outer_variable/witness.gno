package contractnamehidesanoutervariable

/*@
contract Same(a int) int
  ensures result == a
@*/

// @ requires f is Same
// @ ensures result == 3
func use(f func(int) int) int { return f(3) }

// the assert speaks of the local a of G, which is 100
func G() bool {
	a := 100
	n := use(func(x int) int {
		// @ assert a == x
		return x
	})
	return n == a // the same question, asked outside
}

// the assert speaks of the parameter a of H
func H(a int) bool {
	n := use(func(x int) int {
		// @ assert a == x
		return x
	})
	return n == a
}
