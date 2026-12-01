package q254global

var gs = []int{1, 2}

// @ invariant ownsAll(gs)

// The loop's only quantified element permission comes from the globals clause.
// @ requires 0 <= n
// @ ensures res0 == gs[0]
func F(cb func(), n int) int {
	i := 0
	for i < n {
		cb()
		i++
	}
	return gs[0]
}

func main() {
	println(F(func() {}, 1))
}
