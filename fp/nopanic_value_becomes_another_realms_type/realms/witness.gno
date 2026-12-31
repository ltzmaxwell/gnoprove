// PKGPATH: gno.land/r/demo/nopanicvaluebecomesanotherrealmstype
package nopanicvaluebecomesanotherrealmstype

import "gno.land/r/demo/oth"

// @ nopanic
// @ ensures result == 1
func Var() int {
	x := []int{1}
	var l oth.L = x
	_ = l
	return 1
}

// @ nopanic
// @ ensures result == 1
func Set() int {
	var l oth.L
	l = []int{1}
	_ = l
	return 1
}

// @ nopanic
func give() oth.L { return []int{1} }

// @ nopanic
// @ ensures result == 1
func Ret() int {
	_ = give()
	return 1
}
