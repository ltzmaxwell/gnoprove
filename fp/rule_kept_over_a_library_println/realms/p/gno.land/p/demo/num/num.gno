package num

type C struct{ N int }

func (c *C) Error() string {
	c.N++
	return ""
}

type Q struct{ c *C }

func NewQ(c *C) *Q  { return &Q{c} }
func (q *Q) Bump() { println(q.c) }
