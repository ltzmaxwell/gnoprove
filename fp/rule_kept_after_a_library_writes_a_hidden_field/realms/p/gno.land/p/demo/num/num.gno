package num

type Box struct{ N int }

type D struct{ b *Box }

func NewD(b *Box) *D { return &D{b} }

func (d *D) Go() { d.b.N = 5 }
