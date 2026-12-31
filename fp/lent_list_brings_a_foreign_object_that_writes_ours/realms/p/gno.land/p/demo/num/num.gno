package num

type Box struct{ N int }

type Doer struct{ n int }

func NewDoer() *Doer { return &Doer{} }

func (d *Doer) Do(b *Box) { b.N = 5 }

type L struct{ f func([]*Doer) }

func NewL(x *Doer) *L { return &L{func(l []*Doer) { l[0] = x }} }

func (t *L) Run(b *Box) {
	l := make([]*Doer, 1)
	t.f(l)
	l[0].Do(b)
}
