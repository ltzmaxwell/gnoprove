package ticketnilbundleout

type T struct{ n int }

/*@
predicate NN(r int) { r >= 0 }
@*/

// @ requires owns(t.n)
// @ ensures owns(NN(result))
func G(t *T) (r int) {
	r = 0
	if t == nil {
		r = -5
	}
	// @ fold owns(NN(r))
	return r
}
