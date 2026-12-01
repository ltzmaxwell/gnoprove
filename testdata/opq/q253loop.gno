package q253loop

// Each turn makes its own slice, forgets it across an opaque call, so the
// element read after it is the unknown one: the same label, a fresh execution.
// @ ensures res0 == 1
func F(cb func(), n int) int {
	r := 0
	for i := 0; i < n; i++ {
		s := []int{1, 2}
		cb()
		r = s[0]
	}
	return r
}

func main() {
	println(F(func() {}, 2))
}
