package num

type Box struct{ N int }

func (b *Box) Put(x *Box) { x.N = 5 }

func (b *Box) Me() *Box { return b }

type Putter interface{ Put(x *Box) }

type W struct{ *Box }

type V struct{ W }

type L struct {
	B    *Box
	Next *L
}

func (l *L) Set() { l.Next.B.N = 5 }

func (l *L) Fill(b *Box) { l.B.N, b.N = 5, 5 }

func (l *L) Put(b *Box) { l.B = b }

type Tr struct {
	B    *Box
	L, R *Tr
}

func (t *Tr) Set() {
	if t.L != nil {
		t.L.Set()
	}
	t.B.N = 5
}

func SetL(l *L) { l.Next.B.N = 5 }
