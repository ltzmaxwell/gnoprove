// On the base: INTERNAL: ... calls with the wrong number of arguments:
// appendInt, and appendInt declared twice. The model of append on []int is
// a method appendInt too (stdlibs/time format.gno).
package demo

func appendInt(b []int, x int, width int) []int {
	return append(b, x)
}

func Two() []int { return appendInt(nil, 1, 0) }
