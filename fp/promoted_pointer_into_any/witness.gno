package promotedpoin

type T struct{ n int }
type B struct{ P *T }
type A struct{ B }

// @ ensures result == (any(a.P) == nil)
func F(a A) bool { return a.P == nil }
