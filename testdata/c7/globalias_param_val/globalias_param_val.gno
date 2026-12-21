package globalias_param_val

type A struct{ n int }

var gs A

// gs is never addressed, so no caller can pass it: the A180 refusal is
// lifted and the claim verifies with p's separation premise.
// @ requires owns(p.n)
// @ ensures owns(p.n) && res0 == 0
func Bump(p *A) int {
	p.n = 0
	gs.n = 5
	return p.n
}
