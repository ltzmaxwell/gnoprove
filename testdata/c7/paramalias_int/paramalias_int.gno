package paramalias_int

// Div(&x, &x) panics: *q = 0 zeroes the divisor. The automatic grants on
// p and q must print a separation premise.
func Div(p, q *int) int {
	*p = 1
	*q = 0
	return 10 / *p
}
