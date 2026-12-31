package anycomparedw

type T struct{ n int }

// @ requires q == nil
// @ ensures result == (any(p) != q)
func F(p, q *T) bool { return true }
