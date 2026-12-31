package contractsofvaluesfromalaterfile

type A struct{ n int }

// @ requires x >= 0
func (a *A) Put(x int) { total = x }

// @ requires x >= 0
func put(x int) { total = x }

// @ requires a != nil && b != nil && owns(a.n) && owns(b.n)
func both(a, b *A) {
	if a == b {
		total = -5
	}
}
