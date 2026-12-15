package a

// @ invariant Counter(c): c.count >= 0
type Counter struct {
	count int
}

type I interface{ m() }

type W struct{ c *Counter }

func (w *W) m() {}

var reg I

func New() *Counter {
	c := &Counter{}
	reg = &W{c: c}
	return c
}

// @ requires owns(reg.(*W).c) && owns(reg.(*W).c.count)
func Break() {
	w := reg.(*W)
	w.c.count = -1
}

// @ ensures result >= 0
func Read(c *Counter) int {
	return c.count
}
