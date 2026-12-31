package valuemethodo

type M map[string]int
// @ pure
// @ ensures result == (m == nil)
func (m M) Empty() bool { return m == nil }
// @ requires p != nil && owns(*p)
// @ ensures  owns(*p)
// @ ensures  result == p.Empty()
func F(p *M) bool { return false }
func T1() bool { p := new(M); return F(p) == p.Empty() }
