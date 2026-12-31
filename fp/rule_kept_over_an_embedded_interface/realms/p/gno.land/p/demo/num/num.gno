package num

type Box struct{ N int }

type C struct{ N int }
type Q struct{ m map[int]*C }
func NewQ() *Q { return &Q{} }
func (q *Q) Keep(c *C) { q.m = map[int]*C{0: c} }
type Upper interface{ Up() }
type up struct{ q *Q }
func (u *up) Up() { u.q.m[0].N++ }
type Wide interface{ Up(); extra() }
type H struct{ Upper }
func (h *H) extra() {}
type N struct{ n int }
func (n *N) Up() { n.n++ }
func (n *N) extra() {}
func raise(w Wide) { w.Up() }
func (q *Q) Bump() { raise(&H{&up{q}}) }
