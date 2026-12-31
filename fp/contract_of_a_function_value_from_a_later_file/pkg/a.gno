package contractofafunctionvaluefromalaterfile

// @ invariant total >= 0
var total int

// @ ensures result >= 0
func F() int {
	f := put
	f(-5)
	return total
}
