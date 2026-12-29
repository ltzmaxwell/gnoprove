package mcrc189

// @ requires owns(*c) && 0 <= *c && *c < 100
// @ ensures owns(*c) && *c == old(*c) + 1 && result != nil && owns(result)
func mk(c *int) map[int]int {
	*c++
	return map[int]int{}
}

// @ requires owns(*c) && 0 <= *c && *c < 100
// @ ensures owns(*c) && *c == old(*c) + 1
func ix(c *int) int {
	*c++
	return 1
}

// @ ensures result == 3
func F1() int {
	c := 0
	mk(&c)[ix(&c)]++
	return c
}
