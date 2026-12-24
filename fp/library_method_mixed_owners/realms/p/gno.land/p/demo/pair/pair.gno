package pair

type Box struct{ V int }

type Pair struct{ B *Box }

// Set runs as the owner of p, but writes p.B, which may be another's.
func (p *Pair) Set() { p.B.V = 2 }
