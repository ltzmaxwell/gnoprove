package inferuncontracted

// A callee with no contract says nothing about what it touches, so no
// footprint can be inferred through it.

type T struct {
	n int
}

func bump(x int) int { return x + 1 }

// @ ensures p.n == old(p.n) + 1
func inferUncontracted(p *T) { p.n = bump(p.n) }
