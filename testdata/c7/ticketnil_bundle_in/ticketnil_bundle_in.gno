package ticketnilbundlein

type T struct{ n int }

/*@
predicate P(t *T) { owns(t.n) }
@*/

// @ requires owns(P(t))
// @ ensures result >= 0
func G(t *T) int {
	// @ unfold owns(P(t))
	// @ fold owns(P(t))
	if t == nil {
		return -5
	}
	return 0
}
