package loopsteprunsacallbacktwice

/*@
contract Mk(c *int) *U
  requires owns(*c) && 0 <= *c && *c < 100
  ensures owns(*c) && *c == old(*c) + 1 && result != nil && owns(result.m) && result.m != nil
@*/

type U struct{ m map[int]int }

// @ requires owns(*c) && 0 <= *c && *c < 100
// @ ensures owns(*c) && *c == old(*c) + 1 && result != nil && owns(result.m) && result.m != nil
func mk(c *int) *U { *c++; return &U{map[int]int{}} }

// @ requires owns(*c) && *c == 0
// @ requires f is Mk
// @ ensures result == 2
func step(c *int, f func(c *int) *U) int {
	i := 0
	// @ invariant 0 <= i && i <= 1 && owns(*c)
	// @ invariant *c == 2*i && ClosureEnv(f)
	for ; i < 1; f(c).m[1]++ {
		i++
	}
	return *c
}

func F() int {
	c := new(int)
	return step(c, mk)
}
