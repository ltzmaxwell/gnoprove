package paramalias_glob

var h int

func G() *int { return &h }

// Div(G()) panics: h = 0 zeroes the divisor through p.
func Div(p *int) int {
	*p = 1
	h = 0
	return 10 / *p
}
