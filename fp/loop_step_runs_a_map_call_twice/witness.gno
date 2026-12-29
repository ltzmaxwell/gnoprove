package loopsteprunsamapcalltwice

type O struct{ k int }

// @ requires owns(*c) && 0 <= *c && *c < 100
// @ ensures owns(*c) && *c == old(*c) + 1 && result != nil && owns(result)
func mk(c *int, k int) map[int]int {
	*c++
	return map[int]int{}
}

// @ requires owns(o.k)
// @ ensures owns(o.k) && result == 1
func (o *O) mk() int {
	o.k = 1
	return 1
}

// @ requires owns(*c) && owns(o.k) && *c == 0
// @ ensures result == 2
func step(c *int, o *O) int {
	i := 0
	// @ invariant 0 <= i && i <= 1 && owns(*c) && owns(o.k)
	// @ invariant *c == 2*i
	for ; i < 1; mk(c, o.mk())[1]++ {
		i++
	}
	return *c
}

func F() int {
	c := 0
	return step(&c, &O{})
}
