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

// @ requires owns(G) && G.P != nil
// @ ensures result == 7
func A10() (result int) {
	if G.P == nil {
		return 1
	}
	return 1
}

// @ requires owns(G)
// @ ensures result == 7
func GV() (result int) {
	if G.P == nil {
		return 1
	}
	return 1
}

// @ requires owns(*G.P)
// @ ensures result == 7
func B1(G PQ) (result int) {
	if G.P == nil {
		return 1
	}
	return 1
}
