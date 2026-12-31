package copyofapackagestruct

type T struct{ x int }

type E struct{ t T }

var g E

// @ requires owns(g.t.x)
// @ ensures  owns(g.t.x) && result == 3
func F() int {
	p := &g.t
	p.x = 5
	f := g
	p.x = 3
	return f.t.x
}
