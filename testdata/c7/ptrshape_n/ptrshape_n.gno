package ptrshape_n

type A struct{ n int }
type C struct {
	n int
	m int
}

// A and C differ in shape, so a write to pc.n never reaches pa.n.
// @ ensures res0 == 5
func W(pa *A, pc *C) int {
	pa.n = 0
	pc.n = 5
	return pa.n
}

func main() { println(W(&A{}, &C{})) }
