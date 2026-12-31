package num

type Box struct{ N int }

type Setter interface {
	SetB(b *Box)
	extra()
}

type N struct{ n int }

func (n *N) SetB(b *Box) {}
func (n *N) extra()      {}

type D struct{ s Setter }

func NewD(s Setter) *D     { return &D{s} }
func (d *D) Do(b *Box) { d.s.SetB(b) }
