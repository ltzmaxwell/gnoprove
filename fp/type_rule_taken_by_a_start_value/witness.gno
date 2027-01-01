package typeruletakenbyastartvalue

type T struct{ n, m int }

// @ invariant T(t): t.n == t.m

// @ ensures result == 0
func Use(t *T) int { return t.n - t.m }

var v = Use(&T{3, 0})
