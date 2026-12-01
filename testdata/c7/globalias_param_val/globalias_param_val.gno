package globalias_param_val

type A struct{ n int }

var gs A

// gs is never addressed, so no caller can pass it: a needless but sound
// refusal (A180), pinned so lifting it is deliberate.
// @ requires owns(p.n)
// @ ensures owns(p.n) && res0 == 0
func Bump(p *A) int {
	p.n = 0
	gs.n = 5
	return p.n
}
