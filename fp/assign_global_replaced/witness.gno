package asr

type T struct{ X int }

var g T

// @ ensures g.X == 3 && result == 7
func renew() int { g = T{3}; return 7 }

// @ ensures result == 7
func Store() int {
	g.X = renew()
	return g.X
}
