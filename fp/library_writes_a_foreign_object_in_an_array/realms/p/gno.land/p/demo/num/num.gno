package num

type Box struct{ N int }

type S struct{ X *Box }

func Set(a [1]*S) { a[0].X.N = 5 }
