package a

type PQ struct {
	P *int
	Q *int
}

// @ requires owns(*(v.P)) && owns(*(v.Q))
// @ ensures result == 1
func Paren(v PQ) (result int) {
	*v.P = 1
	*v.Q = 2
	return *v.P
}
