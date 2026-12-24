// PKGPATH: gno.land/p/demo/ebox
package ebox

type Box struct{ V int }

func (b *Box) Set(v int) { b.V = v }

func SetF(b *Box, v int) { b.V = v }

type Node struct{ B *Box }

func (n *Node) SetIn(v int) { n.B.V = v }

type Setter interface{ SetIn(int) }

func (b *Box) Each(f func(*Box)) { f(b) }
func (b *Box) Self() *Box        { return b }
func (n *Node) Take(b *Box)      { b.V = 2 }
func (b *Box) Copy(o *Box)       { o.V = 2 }
func (n Node) Val(v int)         { n.B.V = v }
func Via(b *Box)                 { b.Set(2) }
func Mk(b *Box) *Node            { return &Node{b} }
func MkV(b *Box) Node            { return Node{b} }
func Fun(b *Box)                 { f := func() { b.V = 2 }; f() }

type Taker interface{ Take(*Box) }
type Multi struct {
	B *Box
	N *Node
	A *Node
}

var Glob = &Node{}

func (m *Multi) P1(o *Node)          { o.Take(m.B) }
func (m *Multi) P2(o *Node)          { r := m.N; if o != nil { r = o }; r.Take(m.B) }
func (m *Multi) P3(f func() *Node)   { r := m.N; if f != nil { r = f() }; r.Take(m.B) }
func (m *Multi) P4()                 { r := m.N; if m.A == nil { r = Glob }; r.Take(m.B) }
func (m *Multi) P5(t Taker)          { var r Taker = m.N; if t != nil { r = t }; r.Take(m.B) }
func (m *Multi) P6(v any)            { r := m.N; if v != nil { r = v.(*Node) }; r.Take(m.B) }
func (m *Multi) P7(v any)            { m.A = v.(*Node); r := m.N; if v != nil { r = m.A }; r.Take(m.B) }
func (m *Multi) P8(l []*Node)        { r := m.N; for _, x := range l { r = x }; r.Take(m.B) }
func (m *Multi) P9()                 { m.N.Take(m.B) }
func (m *Multi) P10(o *Node)         { m.in(o) }
func (m *Multi) in(o *Node)          { r := m.N; if o != nil { r = o }; r.Take(m.B) }
func (m *Multi) P11(o *Node)         { m.A = o; m.A.Take(m.B) }
func (m *Multi) P12()                { m.self().N.Take(m.B) }
func (m *Multi) self() *Multi        { return m }
func (m *Multi) P13()                { x := &Node{m.B}; x.SetIn(2) }
func (m *Multi) P14(f func(*Box))    { f(m.B) }
func (m *Multi) P15(o *Node)         { o.B = m.B; o.SetIn(2) }
