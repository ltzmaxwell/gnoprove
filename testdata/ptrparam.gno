// A write through a pointer parameter names the parameter's own cell, and
// an addressed local defined by a multi-value := gets its cell allocated.
package ptrparam

// @ requires acc(*n) && *n < 9223372036854775807
// @ ensures  acc(*n) && *n == old(*n) + 1
func bump(n *int) {
	*n = *n + 1
}

// @ ensures res0 == 1 && res1 == 2
func pair() (int, int) {
	return 1, 2
}

// @ ensures res0 == 3
func Bumped() int {
	a, b := pair()
	bump(&a)
	return a + b - 1
}
