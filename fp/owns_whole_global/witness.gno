package w4

type PQ struct {
	P *int
	Q *int
}

var G PQ

// @ requires owns(G) && 1 > 0
// @ ensures result == 7
func A1() (result int) {
	if G.P == nil {
		return 1
	}
	return 1
}
