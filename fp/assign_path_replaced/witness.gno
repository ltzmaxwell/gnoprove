package asgpath

type Node struct {
	X    int
	Next *Node
}

// @ requires owns(p.Next)
// @ ensures owns(p.Next) && p.Next == q && result == 2
func (p *Node) link(q *Node) int { p.Next = q; return 2 }

// The VM reads p.Next before the call, so the store lands in a and b keeps 5.
// @ ensures result == 2
func Store() int {
	a, b := &Node{X: 1}, &Node{X: 5}
	p := &Node{Next: a}
	p.Next.X = p.link(b)
	return b.X
}
