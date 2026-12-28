package stra177

type T struct{ K, N int }

/*@raw
predicate Q(t: Ref) { acc(t.T_K) && acc(t.T_N, t.T_K == 0 ? none : write) }
@*/

// @ requires cb != nil
// @ ensures result == 0
func F(cb func(*T)) int {
	t := &T{}
	// @ fold Q(t)
	cb(t)
	// @ unfold Q(t)
	return t.K
}
