package structadt

type span struct {
	lo int
	hi int
}

// An array of struct values holds the values, so an element read is the
// ADT a variable of the element type holds, not a reference.
var spans = [2]span{{lo: 1, hi: 2}, {lo: 3, hi: 4}}

// @raw requires 0 <= i && i < |glob_spans()|
func inside(i int, x int) bool {
	s := spans[i]
	return s.lo <= x && x <= s.hi
}

// @ ensures res0 == 3
func width() int {
	a := [2]span{{lo: 1, hi: 2}, {lo: 3, hi: 6}}
	s := a[1]
	return s.hi - s.lo
}

type inner struct{ n int }

type outer struct{ in inner }

// o.in has its address taken, so it is a heap object of its own and o.in.n
// is a location in it: written in place, not rebuilt as a value.
// @ requires acc(o.in) && acc(o.in.n)
// @ ensures  acc(o.in) && acc(o.in.n) && res0 == o.in
func point(o *outer) *inner {
	o.in.n = 5
	return &o.in
}
