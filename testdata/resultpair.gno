package resultpair

// Two results: `result3` names neither, and is refused by name.

// @ ensures result3 == a
func split(a int) (int, int) {
	return a, a + 1
}
