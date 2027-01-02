package lw

type T struct{ N int }

type K struct{ N int }

func (p *T) List() []int { return []int{1} }

// Use writes the list p's own method makes.
func (d *K) Use(p *T) {
	q := p.List()
	q[0] = 5
}
