package contractsofvaluesfromalaterfile

// @ invariant total >= 0
var total int

// @ ensures result >= 0
func Meth() int {
	a := &A{}
	f := a.Put
	f(-5)
	return total
}

func run(f func(int)) { f(-5) }

// @ ensures result >= 0
func Arg() int {
	run(put)
	return total
}

// @ ensures result >= 0
func Apart() int {
	x := &A{}
	f := both
	f(x, x)
	return total
}
