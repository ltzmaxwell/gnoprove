package ofcz

type U struct{ n int }

func Bad(u *U) *T { u.n = 3; return (*T)(u) }
