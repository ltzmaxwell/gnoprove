package num

type Box struct{ N int }

type L struct {
	B    *Box
	Next *L
}

func (l *L) Set() { l.Next.B.N = 5 }
