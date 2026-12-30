package fnarg3

import "x/fnlib"

// A method value passed as the function; the VM returns 1 (shape 3, 3b).

type Inner struct{ n int }

// @ requires acc(s.n)
// @ ensures  acc(s.n) && (old(s.n) < 100 ==> s.n == old(s.n) + 1)
func (s *Inner) bump() {
	if s.n < 100 {
		s.n++
	}
}

type Outer struct{ in *Inner }

// @ requires acc(o.in) && acc(o.in.n)
// @ ensures  acc(o.in) && acc(o.in.n) && res0 == 0
func Do3(o *Outer) int {
	o.in.n = 0
	fnlib.Run(o.in.bump)
	return o.in.n
}

type Leaf struct{ n int }

type Node struct{ child *Leaf }

// @ requires acc(p.child) && acc(p.child.n)
// @ ensures  acc(p.child) && acc(p.child.n) && (old(p.child.n) < 100 ==> p.child.n == old(p.child.n) + 1)
func (p *Node) deep() {
	if p.child.n < 100 {
		p.child.n++
	}
}

// 3b: a local receiver whose method writes one level deeper.
// @ ensures res0 == 0
func Do3b() int {
	p := &Node{child: &Leaf{}}
	fnlib.Run(p.deep)
	return p.child.n
}
