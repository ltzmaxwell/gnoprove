package w5

type PQ struct {
	P *int
	Q *int
}

var G PQ

// @ requires acc(G.P)
// @ ensures result == 7
func GX() (result int) {
	if G.P == nil {
		return 1
	}
	return 1
}

// @ requires acc(G.P) && 1 > 0
// @ ensures result == 7
func GX2() (result int) {
	if G.P == nil {
		return 1
	}
	return 1
}

// @ ensures result == 7
func L1() (result int) {
	i := 0
	// @ invariant owns(G) && 0 <= i && i <= 1
	for i < 1 {
		if G.P == nil {
			i++
		} else {
			i++
		}
	}
	return 1
}
