package demo

// Four places a value reached Viper in a sort its target did not hold.

// 1. `x[i], _ = f()`: the blank catches the second result, so it takes the
// callee's second result sort (here error, a Ref), not Int.

// @ ensures res0 == 7 && res1 == nil
func pair() (res0 int64, res1 error) { return 7, nil }

// @ requires acc(out)
// @ requires forall k int :: 0 <= k && k < len(out) ==> acc(out[k])
// @ requires 0 <= i && i < len(out)
// @ ensures  acc(out)
// @ ensures  forall k int :: 0 <= k && k < len(out) ==> acc(out[k])
// @ ensures  0 <= i && i < len(out) && out[i] == 7
func fill(out []int64, i int) {
	out[i], _ = pair()
}

// 2. A slice of arrays: each element is an array value, a sequence, as an
// array local is -- so ranging over it or indexing it reads a sequence.

// @ requires acc(xs)
// @ requires forall k int :: 0 <= k && k < len(xs) ==> acc(xs[k])
// @ requires 0 <= i && i < len(xs)
// @ ensures  acc(xs)
// @ ensures  forall k int :: 0 <= k && k < len(xs) ==> acc(xs[k])
// @ ensures  0 <= i && i < len(xs) && len(xs[i]) == 2 && res0 == xs[i][1]
func second(xs [][2]int, i int) (res0 int) {
	p := xs[i]
	return p[1]
}

// @ requires acc(xs)
// @ requires forall k int :: 0 <= k && k < len(xs) ==> acc(xs[k])
// @ requires 0 <= i && i < len(xs)
// @ ensures  acc(xs)
// @ ensures  forall k int :: 0 <= k && k < len(xs) ==> acc(xs[k])
// @ ensures  0 <= i && i < len(xs) && len(xs[i]) == 2 && xs[i][0] == 3 && xs[i][1] == 4
func setPair(xs [][2]int, i int) {
	xs[i] = [2]int{3, 4}
}

// @ ensures res0 == 4
func literal() (res0 int) {
	xs := [][2]int{{1, 2}, {3, 4}}
	return xs[1][1]
}

// Ranging over one reads each element as a sequence too.
// @ requires acc(xs)
// @ requires forall k int :: 0 <= k && k < len(xs) ==> acc(xs[k])
// @ ensures  acc(xs)
// @ ensures  forall k int :: 0 <= k && k < len(xs) ==> acc(xs[k])
func walk(xs [][2]string) (res0 string) {
	out := ""
	// @ invariant acc(xs)
	// @ invariant forall k int :: 0 <= k && k < len(xs) ==> acc(xs[k])
	// @ invariant 0 <= i_range && i_range <= len(xs)
	for _, kv := range xs {
		out = kv[0] + kv[1]
	}
	return out
}

// 3. A whole array assigned to an array field the package slices: the field
// is a header over a buffer, so the value's elements are written into it.

type Gen struct {
	rsl [4]uint64
}

// @ requires acc(g.rsl)
// @ ensures  acc(g.rsl)
func (g *Gen) view() []uint64 { return g.rsl[:] }

// @ requires accAll(g.rsl) && len(g.rsl) == 4
// @ ensures  accAll(g.rsl) && len(g.rsl) == 4
// @ ensures  g.rsl[0] == seed[0] && g.rsl[3] == seed[3]
func (g *Gen) Seed(seed [4]uint64) {
	g.rsl = seed
}

// 4. `defer f()` where f has results: Go discards them, Viper binds them.

type Mon struct{ n int }

// @ requires acc(m.n) && m.n < 100
// @ ensures  acc(m.n) && m.n == old(m.n) + 1 && res0 == m.n
func (m *Mon) Done() (res0 int) {
	m.n = m.n + 1
	return m.n
}

// @ requires acc(m.n) && m.n < 100
// @ ensures  acc(m.n) && m.n == old(m.n) + 1
func closeIt(m *Mon) {
	defer m.Done()
}
