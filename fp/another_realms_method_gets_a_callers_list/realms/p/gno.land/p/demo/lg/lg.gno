package lg

type T struct{ N int }

func (p *T) Put(q []int) { q[0] = 5 }

// Give has p's own method write a list it makes.
func Give(p *T) {
	q := []int{1}
	p.Put(q)
}
