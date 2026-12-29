package wholecmp

import "math/rand"

// @ ensures result
func T() bool {
	p := &rand.PCG{}
	p.Seed(1, 2)
	return *p == rand.PCG{}
}
