package heldpromoted

type T struct{ n int }

type B struct{ p *T }

type A struct{ *B }

func Cell() **T {
	b := &B{}
	return &b.p
}

// @ ensures result == 1
func F() int {
	a := &A{&B{}}
	if a.p != nil {
		return 1
	}
	return 0
}
