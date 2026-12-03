package sr_iface

// A self-referring type through an interface field: an interface method call
// is opaque and may write the deep cells.
type I interface {
	Set()
}

type N struct {
	next I
	val  int
}

func (n *N) Set() { n.next.(*N).val = 7 }

// @ ensures res0 == 0
func F() int {
	n := &N{next: &N{next: &N{}}}
	n.next.Set() // e.g. n.next.(*N).next.(*N).val = 7
	return n.next.(*N).next.(*N).val
}
