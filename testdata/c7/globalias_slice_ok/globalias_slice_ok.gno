package globalias_slice_ok

type A struct{ n int }

var ga = &A{}
var gs = []*A{ga}

// @ requires owns(gs) && len(gs) == 1 && owns(gs[0]) && owns(gs[0].n)
// @ ensures res0 == 0
func Bump() int {
	gs[0].n = 0
	return gs[0].n
}
