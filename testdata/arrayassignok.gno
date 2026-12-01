package arrayassign

// A whole-array assignment to a local no slice or pointer shares is
// unobservable, so it stays supported. Element writes after a slice are
// in-place in both Go and the VM.

// @ ensures res0 == 7
func LocalWhole() int {
	a := [2]int{}
	a = [2]int{7, 9}
	return a[0]
}

// No field of P is addressed anywhere, so a whole-struct assignment
// detaches nothing observable and stays supported.

type P struct{ X int }

// @ ensures res0 == 7
func WholeStructValue() int {
	p := P{}
	p = P{X: 7}
	return p.X
}

// @ ensures res0 == 5
func ElementWise() int {
	a := [2]int{}
	s := a[:]
	a[0] = 5
	a[1] = 6
	return s[0]
}
