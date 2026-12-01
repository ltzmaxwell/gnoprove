package r10

type I interface{ M() }
type T struct{ X int }

// local object handed in by the caller of Bad, kept in a package var only by the refused function
var kept *T

func Bad(p *T) {
	defer func() { recover() }()
	if kept != nil {
		kept.X = 7
	}
	kept = p
}

// @ ensures res0 == 0
func Good(i I) int {
	p := &T{}
	Bad(p)
	p.X = 0
	i.M()
	return p.X
}
