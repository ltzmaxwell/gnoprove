// PKGPATH: gno.land/r/demo/tiers
package tiers

import "gno.land/p/demo/ebox"

// The VM runs a library method on a stored object as that object's owner, so
// OK* and Emb* run on a caller's box. Every T* and F* panics.
type Tiers struct{ *ebox.Box }

func Wrap(b *ebox.Box) Tiers { return Tiers{b} }

func (t Tiers) EmbOK()     { t.Set(2) }
func (t Tiers) EmbDefer()  { defer t.Set(2) }
func (t Tiers) EmbFn()     { ebox.SetF(t.Box, 2) }

func OKSet(b *ebox.Box)    { b.Set(2) }
func OKVia(b *ebox.Box)    { ebox.Via(b) }
func OKDeep(m *ebox.Multi) { m.P9() }

func T1(b *ebox.Box) { n := ebox.Node{b}; n.SetIn(2) }
func T2(b *ebox.Box) { n := ebox.Node{b}; p := &n; p.SetIn(2) }
func T3(b *ebox.Box) { n := &ebox.Node{b}; n.SetIn(2) }
func T4(b *ebox.Box) { n := new(ebox.Node); n.B = b; n.SetIn(2) }
func T5(b *ebox.Box) { l := []*ebox.Node{{b}}; l[0].SetIn(2) }
func T6(b *ebox.Box) { l := []ebox.Node{{b}}; l[0].SetIn(2) }
func T7(b *ebox.Box) { m := map[string]*ebox.Node{"a": {b}}; m["a"].SetIn(2) }
func T8(b *ebox.Box) { var n ebox.Node; n.B = b; n.SetIn(2) }
func T9(b *ebox.Box) { b.Each(func(x *ebox.Box) { x.V = 2 }) }
func T10(b *ebox.Box) { b.Self().V = 2 }
func T12(b *ebox.Box) { var s ebox.Setter = &ebox.Node{b}; s.SetIn(2) }
func T13(b *ebox.Box) { n := mk(b); n.SetIn(2) }
func T14(b *ebox.Box) { keep.B = b; keep.SetIn(2) }
func T15(b *ebox.Box) { a := [1]ebox.Node{{b}}; a[0].SetIn(2) }
func T16(b *ebox.Box) { keep.Take(b) }
func T17(b *ebox.Box) { x := &ebox.Box{}; x.Copy(b) }
func T18(b *ebox.Box) { n := ebox.Mk(b); n.SetIn(2) }
func T19(b *ebox.Box) { ebox.Mk(b).SetIn(2) }
func T20(b *ebox.Box) { defer func() { recover().(*ebox.Node).SetIn(2) }(); panic(&ebox.Node{b}) }
func T21(b *ebox.Box) { ebox.MkV(b).Val(2) }
func T22(b *ebox.Box) { (*ebox.Box).Set(b, 2) }
func T23(b *ebox.Box) { ebox.Fun(b) }

var keep = &ebox.Node{}

func mk(b *ebox.Box) *ebox.Node { return &ebox.Node{b} }

func node() *ebox.Node { return keep }

func F1(m *ebox.Multi)  { m.P1(keep) }
func F2(m *ebox.Multi)  { m.P2(keep) }
func F3(m *ebox.Multi)  { m.P3(node) }
func F4(m *ebox.Multi)  { m.P4() }
func F5(m *ebox.Multi)  { m.P5(keep) }
func F6(m *ebox.Multi)  { m.P6(keep) }
func F7(m *ebox.Multi)  { m.P7(keep) }
func F8(m *ebox.Multi)  { m.P8([]*ebox.Node{keep}) }
func F10(m *ebox.Multi) { m.P10(keep) }
func F11(m *ebox.Multi) { m.P11(keep) }
func F14(m *ebox.Multi) { m.P14(func(b *ebox.Box) { b.V = 2 }) }
func F15(m *ebox.Multi) { m.P15(keep) }
