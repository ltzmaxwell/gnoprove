package p7b

// scalar captured by a literal handed to a function value
// @ ensures res0 == 1
func Run(keep func(func()), fire func()) int {
	n := 1
	keep(func() { n = 7 })
	n = 1
	fire()
	return n
}
