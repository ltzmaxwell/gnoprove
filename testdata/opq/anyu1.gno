package u1

import "x/lib"

// @ ensures res0 == 0
func S() int {
	x := any([]*lib.T{&lib.T{}})
	lib.SetAnyS(x)
	return x.([]*lib.T)[0].X
}

// @ ensures res0 == 0
func M() int {
	x := any(map[string]*lib.T{"k": &lib.T{}})
	lib.SetAnyM(x)
	return x.(map[string]*lib.T)["k"].X
}

// @ ensures res0 == 0
func H() int {
	x := any(lib.H{P: &lib.T{}})
	lib.SetAnyH(x)
	return x.(lib.H).P.X
}

// @ ensures res0 == 0
func HH() int {
	x := any(&lib.HH{H: lib.H{P: &lib.T{}}})
	lib.SetAnyHH(x)
	return x.(*lib.HH).H.P.X
}
