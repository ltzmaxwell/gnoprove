package num

type Box struct{ N int }

type Q struct{ N int }

func (q *Q) Put(b *Box) { b.N = 5 }
