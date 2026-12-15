package a

// @ invariant Counter(c): c.count >= 0
type Counter struct {
	count int
}

var reg any

func New() *Counter {
	c := &Counter{}
	reg = c
	return c
}

// @ requires owns(reg.(*Counter).count)
func Break() {
	c := reg.(*Counter)
	c.count = -1
}

// @ ensures result >= 0
func Read(c *Counter) int {
	return c.count
}
