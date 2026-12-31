package num

type C struct{ N int }

type Q struct{ m map[int]*C }

func NewQ() *Q          { return &Q{} }
func (q *Q) Keep(c *C) { q.m = map[int]*C{0: c} }
func (q *Q) Bump()     { q.m[0].N++ }

func Do(q *Q, c *C) {
	f := (*Q).Keep
	f(q, c)
}
