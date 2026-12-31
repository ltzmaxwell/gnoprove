package num

type Box struct{ N int }

type Setter interface{ SetB(b *Box) }
type q struct{ n int }
func (q *q) SetB(b *Box) { b.N = 5 }
type Wide interface{ SetB(b *Box); extra() }
type H struct{ Setter }
func (h *H) extra() {}
type N struct{ n int }
func (n *N) SetB(b *Box) {}
func (n *N) extra() {}
func set(w Wide, b *Box) { w.SetB(b) }
func Set2(b *Box) { set(&H{&q{}}, b) }
