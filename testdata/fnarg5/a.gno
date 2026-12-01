package fnarg5

// helper, in a sibling file, runs the literal at once; the VM returns 1
// (shape 5).

// @ ensures res0 == 0
func Do5() int {
	x := 0
	helper(func() { x = 1 })
	return x
}
