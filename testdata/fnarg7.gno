package fnarg7

import "x/fnlib"

// Witnesses for the fnarg forget: a function value handed to a call that
// may run it. Each holds the permissions it needs, so only its claim fails.

type Box struct{ N int }

/*@
contract Visitor(b *Box) bool
  requires acc(b.N, 1/2)
  ensures  acc(b.N, 1/2)
@*/

// @ requires cb is Visitor
// @ requires acc(b.N, 1/2)
// @ ensures  acc(b.N, 1/2)
func visit(b *Box, cb func(*Box) bool) bool { return cb(b) }

// Do7a: a closure assigning a captured local, through a contracted call.
// @ requires acc(b.N, 1/2)
// @ ensures  acc(b.N, 1/2) && res0 == 0
func Do7a(b *Box) int {
	total := 0
	visit(b, func(x *Box) bool { total = total + 1; return true })
	return total
}

type Inner struct{ n int }

// @ requires acc(s.n)
// @ ensures  acc(s.n) && (old(s.n) < 100 ==> s.n == old(s.n) + 1)
func (s *Inner) bump() {
	if s.n < 100 {
		s.n++
	}
}

// Do7b: a method value on a parameter, run at once.
// @ requires acc(s.n)
// @ ensures  acc(s.n) && res0 == 0
func Do7b(s *Inner) int {
	s.n = 0
	fnlib.Run(s.bump)
	return s.n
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

// Do7c: a method value on a local writing one level deeper.
// @ ensures res0 == 0
func Do7c() int {
	p := &Node{child: &Leaf{}}
	l := p.child
	fnlib.Run(p.deep)
	return l.n
}

// Do7d: a function value of unknown origin, run at once.
// @ requires acc(p.N)
// @ ensures  acc(p.N) && res0 == 0
func Do7d(p *fnlib.T) int {
	f := fnlib.Make(p)
	p.N = 0
	fnlib.Run(f)
	return p.N
}
