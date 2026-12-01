// An unnamed initializer's builtin copy overwrites s[0] after s's own
// initializer has run; the head models s's initializer only.
// @ invariant owns(s) && len(s) == 2 && owns(s[0]) && s[0] == 1
package chalcopy

var s = []int{1, 2}

var _ = copy(s, []int{0})

// @ ensures result == 1
func First() int {
	return s[0]
}
