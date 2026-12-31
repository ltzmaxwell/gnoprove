package num

type Box struct{ N int }

type Wide interface{ SetB(b *Box); extra() }
type q struct{ n int }
func (q *q) SetB(b *Box) { b.N = 5 }
type x struct{ n int }
func (x *x) extra() {}
type N struct{ n int }
func (n *N) SetB(b *Box) {}
func (n *N) extra() {}
func set(w Wide, b *Box) { w.SetB(b) }
func Set2(b *Box) { set(struct{ *q; *x }{&q{}, &x{}}, b) }
