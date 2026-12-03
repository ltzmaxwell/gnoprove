package demo

import "math"

type E struct{ X float64 }

func (e E) Error() string { return "e" }

// @ ensures res == true
func Get() (res bool) {
	m := map[struct{ e error }]int{}
	p := struct{ e error }{E{math.NaN()}}
	m[p] = 1
	_, ok := m[p]
	return ok
}
