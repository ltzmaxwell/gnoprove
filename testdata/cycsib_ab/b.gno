package cycsib_ab

type A struct{ B *B }

type B struct {
	A *A
	V int
}

func Set(a *A) { a.B.A.B.A.B.V = 99 }
