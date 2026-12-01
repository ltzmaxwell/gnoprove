package infertwoptrs

// Two *T pointers: inferring a permission for each would let the prover
// assume a != b, and f(x, x) from another realm would fall outside the
// proof. Refused by name; the author writes owns on each instead.

type T struct {
	n int
}

// @ ensures a.n == old(b.n) + 1
func inferTwoPtrs(a, b *T) { a.n = b.n + 1 }
