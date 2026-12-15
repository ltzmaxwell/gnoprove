package s

import "strconv"

// @ use "mylib/x"

// @ ensures res0 == 42
func F() int {
	n, _ := strconv.Atoi("1")
	return n
}
