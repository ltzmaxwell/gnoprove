package w5

type PQ struct {
	P *int
	Q *int
}

var G PQ

// @ requires acc(G.P) && 1 > 0
// @ ensures result == 7
func GX2() (result int) {
	if G.P == nil {
		return 1
	}
	return 1
}
