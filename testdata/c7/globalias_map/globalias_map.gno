package globalias_map

type A struct{ n int }

var ga = &A{}
var gm = map[string]*A{"k": ga}

// @ requires owns(gm) && owns(gm["k"].n) && owns(ga.n)
// @ ensures res0 == 0
func Bump() int {
	gm["k"].n = 0
	ga.n = 5
	return gm["k"].n
}
