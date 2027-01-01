// A store that converts a value another realm may hold can stop, and leaves
// the object of a type rule as it was written last.
package typehalf

type List []int

// @ invariant Counter(c): c.count >= 0
type Counter struct{ count int }

func New() *Counter { return &Counter{} }

// @ requires owns(c.count)
// @ ensures owns(c.count)
func (c *Counter) Set(xs []int) {
	var l List
	c.count = -1
	l = xs
	c.count = 0
	_ = l
}
