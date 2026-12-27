// PKGPATH: gno.land/r/demo/call
package call

import (
	"gno.land/p/demo/thru"
	"gno.land/r/demo/other"
)

// Run on the VM one by one: every P* panics, P13 to P17 with "illegal
// conversion of readonly or externally stored value", the others with "cannot
// directly modify readonly tainted object". Every R* runs.

func P1(cur realm) { thru.Set(other.Get()) }
func P2(cur realm) { thru.Loop(other.Get()) }
func P3(cur realm) { thru.ViaTwo(other.Get()) }
func P4(cur realm) { thru.ViaPtr(other.Get()) }
func P5(cur realm) { thru.ViaRef(other.Get()) }
func P6(cur realm) { thru.Rec(other.Get(), 2) }
func P7(cur realm) { thru.Late(other.Get()) }
func P8(cur realm) { f := thru.Named(other.Get()); f() }
func P9(cur realm) { thru.ByExpr(other.Get()) }
func P10(cur realm) { h := &thru.Hold{}; thru.Put(h, other.Get()); h.Run() }
func P11(cur realm) { h := &thru.Hold{}; thru.Put(h, other.Get()); h.B.V = 3 }
func P12(cur realm) { d := &thru.Deep{}; thru.PutDeep(d, other.Get()); d.Run() }

func P13(cur realm) { _ = thru.ToTwin(other.Get()) }
func P14(cur realm) { _ = thru.ToAny(other.Get()) }
func P15(cur realm) { _ = thru.ToList(other.Ints()) }
func P16(cur realm) { _ = thru.FixedTwin() }
func P17(cur realm) { _ = other.Twin(cross(cur), &thru.Box{}) }

func P18(cur realm) { r := thru.MkRef(other.Get()); r.Do() }
func P19(cur realm) { r := other.Ref(); r.Do() }
func P20(cur realm) { r := other.Row(); r.Set() }
func P21(cur realm) { e := other.Emb(); e.Do() }
func P22(cur realm) { r := other.Ref(); r.Give(other.Get()) }

func P23(cur realm) { r := other.RefP(); r.Do() }
func P24(cur realm) { e := other.EmbR(); e.Do() }
func P25(cur realm) { e := other.EmbP(); e.Do() }
func P26(cur realm) { t := thru.Pair{&thru.Box{}, other.Ref()}; t.Do() }

func R1(cur realm) { thru.Inc(other.Get()) }
func R2(cur realm) { f := thru.IncLater(other.Get()); f() }
func R3(cur realm) { thru.Shadow(other.Get()) }
func R4(cur realm) { _ = thru.Copy(other.Get()) }
func R5(cur realm) { f := thru.Read(other.Get()); _ = f() }
func R6(cur realm) { h := &thru.Hold{}; thru.Put(h, other.Get()); _ = h }
func R7(cur realm) { _ = other.Get().Self() }
func R8(cur realm) { _ = thru.Same(other.Get()) }
func R9(cur realm) { _ = thru.Value(other.Get()) }
func R10(cur realm) { _ = thru.Text(other.Text()) }
func R11(cur realm) { _ = thru.ToTwin(&thru.Box{}) }

func R12(cur realm) { r := other.Ref(); _ = r.Get() }
func R13(cur realm) { r := thru.MkRef(&thru.Box{}); r.Do() }
func R14(cur realm) { r := other.Ref(); r.Give(&thru.Box{}) }
func R15(cur realm) { other.RefP().Give(&thru.Box{}) }
func R16(cur realm) { r := other.Ref(); r.Inc() }
func R17(cur realm) { t := thru.Pair{other.Get(), thru.MkRef(&thru.Box{})}; t.Do() }
