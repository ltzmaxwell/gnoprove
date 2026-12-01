package sibl2

// Sibling-file call through a slice of maps: B(s) writes s[0]["k"], so the
// false "still zero" claim must fail, but the model keeps m["k"].
// @ ensures res0 == 0
func SliceOfMaps() int {
	m := map[string]int{"k": 0}
	s := []map[string]int{m}
	B(s)
	return m["k"]
}

// Sibling-file call through a map of struct values: C(m) writes p.X.
// @ ensures res0 == 0
func MapOfHolders() int {
	p := &T{}
	m := map[string]Holder{"k": {P: p}}
	C(m)
	return p.X
}
