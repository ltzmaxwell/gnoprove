package sibl2

type T struct {
	X int
}

type Holder struct {
	P *T
}

// B writes through a slice-of-maps argument; A (in a.gno) must not keep m["k"].
func B(s []map[string]int) {
	s[0]["k"] = 7
}

// C writes through a map-with-struct-values argument.
func C(m map[string]Holder) {
	m["k"].P.X = 7
}
