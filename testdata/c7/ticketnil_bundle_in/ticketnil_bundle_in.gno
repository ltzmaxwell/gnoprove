package ticketnilbundlein

type T struct{ n int }

/*@
predicate P(t *T) { owns(t.n) }
@*/

// @ requires owns(P(t))
// @ ensures result >= 0
func G(t *T) int {
	if t == nil {
		return -5
	}
	return 0
}
