package w2

type PQ struct {
	P *int
	Q *int
}

var G PQ

// @ requires owns(*G.P) && owns(*G.Q)
// @ ensures result == 1
func GF() (result int) {
	*G.P = 1
	*G.Q = 2
	return *G.P
}
