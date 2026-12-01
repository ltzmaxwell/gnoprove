package blockscope

// An inner-block redeclaration is a new variable in every function, not
// only inside literals: each gets its own Viper name, and a ghost in the
// inner block names the inner one.

// @ ensures res0 == 1
func plain(c bool) int {
	n := 0
	if c {
		n := 5
		_ = n
	}
	n++
	return n
}

// @ ensures res0 == 3
func nested(c bool) int {
	n := 1
	if c {
		n := 10
		if n > 5 {
			n := 20
			n++
			// @ assert n == 21
		}
		n++
		// @ assert n == 11
	}
	n += 2
	return n
}

// @ ensures res0 == 4
func loopBody() int {
	n := 0
	// @ invariant 0 <= i && i <= 4 && n == 0
	for i := 0; i < 4; i++ {
		n := 100
		_ = n
	}
	n = 4
	return n
}

// @ ensures res0 == 2
func switchCase(k int) int {
	n := 2
	switch k {
	case 1:
		n := 7
		_ = n
	default:
		n := 9
		// @ assert n == 9
		_ = n
	}
	return n
}

// @ ensures res0 == a
func param(a int) int {
	if a > 0 {
		a := 0
		// @ assert a == 0
		_ = a
	}
	return a
}

// `for i = range xs` writes the captured i, so i lives in a cell. Nothing
// here claims the literal's effect; the loop carries the literal's env.
func rangeAssign() int {
	i := 0
	f := func() {
		xs := [0]int{}
		for i = range xs {
		}
	}
	f()
	return i
}

// A call with several results through a function value lends the env.
func multiCall() int {
	n := 0
	f := func() (int, int) {
		n++
		return 1, 2
	}
	a, b := f()
	_, _ = a, b
	return n
}

// After a non-empty `for i = range xs`, i holds the last index.
// @ requires acc(xs, 1/2) && len(xs) > 0
// @ ensures acc(xs, 1/2) && res0 == len(xs) - 1
func rangeLast(xs []int) int {
	i := 0
	// @ invariant acc(xs, 1/2) && len(xs) > 0 && i_range <= len(xs)
	// @ invariant i_range > 0 ==> i == i_range - 1
	for i = range xs {
	}
	return i
}

// An empty range leaves i untouched.
// @ requires acc(xs, 1/2) && len(xs) == 0
// @ ensures acc(xs, 1/2) && res0 == 7
func rangeEmpty(xs []int) int {
	i := 7
	// @ invariant acc(xs, 1/2) && len(xs) == 0 && i_range <= len(xs) && i == 7
	for i = range xs {
	}
	return i
}

// A local named after an unnamed result is its own variable: res0 is a
// string here, and the result is its length.
// @ ensures res0 == 3
func resZero() int {
	res0 := "abc"
	return len(res0)
}

var total int
var limit = 10

func addTotal(d int) { total = d }

// A parameter named after the assigned global total hides it, and a block's
// `limit :=` declares a local, not the unassigned global: the result is the
// global limit, and nothing here needs permission to total.
// @raw ensures res0 == glob_limit()
func shadowGlobal(total int, c bool) int {
	total = total + 1
	if c {
		limit := total
		_ = limit
	}
	return limit
}

// A parameter named res0 is renamed apart from the unnamed result, which is
// what res0 names in the contract.
// @ ensures res0 >= 0 && res0 <= 101
func paramRes0(res0 int) int {
	if res0 < 0 || res0 > 100 {
		return 0
	}
	return res0 + 1
}
