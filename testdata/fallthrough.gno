package demo

// `fallthrough` runs the next clause's body as well. There is no next
// clause in an if/else chain, so a body that ends with it carries a copy
// of the one after -- translated and checked like any other statement,
// which is what makes the copy sound rather than a shortcut.

// Two clauses run, so n gains 1 and then 2.
// @ ensures res0 == 3
func twoClauses() int {
	n := 0
	switch 1 {
	case 1:
		n = n + 1
		fallthrough
	case 2:
		n = n + 2
	case 3:
		n = n + 4
	}
	return n
}

// A chain of them: three clauses run.
// @ ensures res0 == 7
func chained() int {
	n := 0
	switch 1 {
	case 1:
		n = n + 1
		fallthrough
	case 2:
		n = n + 2
		fallthrough
	case 3:
		n = n + 4
	}
	return n
}

// Falling through into default, which is last.
// @ ensures res0 == 9
func intoDefault() int {
	n := 0
	switch 1 {
	case 1:
		n = n + 1
		fallthrough
	default:
		n = n + 8
	}
	return n
}

// The clause fallen into is not guarded by its own test: 2 does not match
// here, and its body runs anyway.
// @ ensures res0 == 3
func ignoresTheNextTest(k int) int {
	n := 0
	switch k {
	case 1:
		n = n + 1
		fallthrough
	case 1000:
		n = n + 2
	}
	if k != 1 {
		return 3
	}
	return n
}
