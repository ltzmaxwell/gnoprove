package num

type Box struct{ N int }

type C struct{ N int }
type Q struct{ m map[int]*C }
func NewQ() *Q { return &Q{} }
func (q *Q) Keep(c *C) { q.m = map[int]*C{0: c} }
func (q *Q) Bump() { q.m[0].N++ }
type Keeper interface{ Keep(c *C) }
func Do(s Keeper, c *C) { f := s.Keep; f(c) }
