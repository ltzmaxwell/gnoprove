package num

type Box struct{ N int }

type Q struct{ N int }

func (q *Q) Put(f func() *Box) { f().N = 5 }
