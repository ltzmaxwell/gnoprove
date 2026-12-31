package startarr

var g = [2]int{1, 2}
var h = g[:]

// @ requires ownsAll(p) && len(p) == 2
// @ ensures  result == 0
func Run(p []int) int {
	x := g[0]
	p[0] = 5
	return g[0] - x
}
