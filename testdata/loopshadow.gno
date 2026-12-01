package demo

// A loop variable may share a parameter's name. The body and the invariant
// mean the loop's variable; the contract and the code after the loop mean
// the parameter, which the loop must leave alone.

// @ requires i <= 9223372036854775804
// @ ensures res == i + 3
func seed(i int64) (res int64) {
	base := i
	res = i
	// @ invariant 0 <= i && i <= 3 && res == base + i
	for i := 0; i < 3; i++ {
		res = res + 1
	}
	return res
}

// @ requires acc(xs, 1/2)
// @ ensures acc(xs, 1/2)
// @ ensures res == i
func match(i int, xs []int) (res int) {
	n := 0
	// @ invariant acc(xs, 1/2) && 0 <= i && i <= len(xs) && n == i
	for i := range xs {
		n = n + 1
	}
	return i
}
