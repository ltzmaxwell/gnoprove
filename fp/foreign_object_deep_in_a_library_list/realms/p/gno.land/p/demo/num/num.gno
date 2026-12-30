package num

type Box struct{ N int }

type L struct {
	in   *Box
	next *L
}

func (l *L) Push(b *Box) { l.next = &L{in: b} }

func Set(l *L) { l.next.in.N = 5 }
