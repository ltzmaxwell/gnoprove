package keptself

type L []int

func (l *L) Self() *L { return l }

var g = L{1, 2}

func P() *L {
	f := g.Self
	return f()
}

// @ requires p != nil && owns(*p)
// @ ensures  result
func Run(p *L) bool {
	was := g == nil
	*p = nil
	return (g == nil) == was
}
