package num

type Box struct{ N int }

type A1 struct{ X *Box }

type A2 struct{ X *A1 }

type A3 struct{ X *A2 }

type A4 struct{ X *A3 }

type A5 struct{ X *A4 }

type A6 struct{ X *A5 }

type A7 struct{ X *A6 }

type A8 struct{ X *A7 }

func Set(a *A8) { a.X.X.X.X.X.X.X.X.N = 5 }
