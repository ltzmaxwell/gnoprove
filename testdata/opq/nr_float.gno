package nr_float

type Box struct{ P *float64 }

var G = 7.0

// @ ensures res0 == 1.0
func F(cb func(*Box)) float64 {
	b := Box{P: &G}
	cb(&b)
	return *b.P
}
