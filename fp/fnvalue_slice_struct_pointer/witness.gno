package demo

type Req struct{ V int }
type S struct{ p *Req }

// @ ensures result == 0
func run(cb func(rs []S)) (res int) {
	rs := []S{{p: &Req{}}}
	q := rs[0].p
	cb(rs)
	return q.V
}
