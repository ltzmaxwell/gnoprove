package num

type Box struct{ N int }

type Doer struct{ n int }

func NewDoer() *Doer { return &Doer{} }

func (d *Doer) Do(b *Box) { b.N = 5 }

type T struct{ f func(b *Box) }

func NewT(d *Doer) *T { return &T{func(b *Box) { d.Do(b) }} }

func (t *T) Run(b *Box) { t.f(b) }
