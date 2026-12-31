package num

type Box struct{ N int }

type S struct{ X *Box }

type Q struct{ N int }

func (q *Q) Put(a [1]*S) { a[0].X.N = 5 }
