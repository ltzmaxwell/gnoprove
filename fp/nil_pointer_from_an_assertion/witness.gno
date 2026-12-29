package nilpointerfromanassertion

type T struct{ n int }

// @ ensures result
func F() bool {
	var p *T
	var x any = p
	var e any
	e, _ = x.(*T)
	return e == nil
}
