// PKGPATH: gno.land/r/demo/mixed
package mixed

import (
	"gno.land/p/demo/hold"
	"gno.land/r/demo/boxes"
	"gno.land/r/demo/other"
)

// Run on the VM one by one: every P* panics "cannot directly modify readonly
// tainted object", every R* runs.

var pr = &hold.Pair{B: boxes.Get()}
var ok = &hold.Pair{B: &hold.Box{}}
var nd = &hold.Node{P: &hold.Pair{B: boxes.Get()}}
var ndf = &hold.Node{P: boxes.Pair()}
var sl = &hold.Sl{Bs: []*hold.Box{boxes.Get()}}
var slp = &hold.SlP{Ps: []*hold.Pair{&hold.Pair{B: boxes.Get()}}}
var mp = &hold.Mp{M: map[string]*hold.Box{"a": boxes.Get()}}
var ifc = &hold.If{S: boxes.Get()}
var ar = &hold.Ar{A: [2]*hold.Box{nil, boxes.Get()}}
var emb = &hold.Emb{boxes.Get()}
var st = &hold.St{I: hold.In{B: boxes.Get()}}
var sls = &hold.SlS{Is: []hold.In{hold.In{B: boxes.Get()}}}
var ls = &hold.List{Next: &hold.List{B: boxes.Get()}}
var vl = hold.Val{B: boxes.Get()}
var pval = hold.Pair{B: boxes.Get()}
var raw = &hold.Raw{Bs: boxes.Ints()}
var late *hold.Pair
var out = &hold.Pair{B: boxes.Get()}
var outok = &hold.Pair{B: &hold.Box{}}
var outsl = &hold.Sl{Bs: []*hold.Box{boxes.Get()}}
var mine = &hold.Box{}

func GetOut() *hold.Pair { return out }
func GetOK() *hold.Pair { return outok }
func GetSl() *hold.Sl { return outsl }

func P1(cur realm) { pr.SetIn() }
func R2(cur realm) { pr.AddIn() }
func R3(cur realm) { pr.SetOwn() }
func R4(cur realm) { _ = pr.Peek() }
func R5(cur realm) { pr.Swap(mine) }
func P6(cur realm) { pr.Both() }
func P7(cur realm) { pr.Local() }
func P8(cur realm) { pr.Defer() }
func P9(cur realm) { pr.Help() }
func P10(cur realm) { hold.SetPair(pr) }
func R11(cur realm) { ok.SetIn() }
func P12(cur realm) { nd.Deep() }
func P13(cur realm) { nd.DeepM() }
func R14(cur realm) { nd.DeepOwn() }
func P15(cur realm) { ndf.DeepOwn() }
func R16(cur realm) { ndf.DeepM() }
func P17(cur realm) { sl.Set() }
func R18(cur realm) { sl.Put(mine) }
func P19(cur realm) { slp.Set() }
func P20(cur realm) { mp.Set() }
func R21(cur realm) { ifc.Set() }
func P22(cur realm) { ar.Set() }
func P23(cur realm) { emb.Set() }
func R24(cur realm) { emb.Add() }
func P25(cur realm) { st.Set() }
func P26(cur realm) { sls.Set() }
func P27(cur realm) { ls.Last() }
func P30(cur realm) { raw.Set() }
func P31(cur realm) { late = &hold.Pair{B: boxes.Get()}; late.SetIn() }
func P32(cur realm) { p := &hold.Pair{B: boxes.Get()}; p.SetIn() }
func P33(cur realm) { p := hold.Pair{B: boxes.Get()}; p.SetIn() }
func P34(cur realm) { p := &hold.Pair{}; p.Swap(boxes.Get()); p.SetIn() }
func P35(cur realm) { (*hold.Pair).SetIn(pr) }
func P36(cur realm) { f := pr.SetIn; f() }
func P37(cur realm) { defer pr.SetIn() }
func P38(cur realm) { nd.P.SetIn() }
func R39(cur realm) { pr.B.Add() }
func R40(cur realm) { boxes.Pair().SetIn() }
func R41(cur realm) { other.Same().SetIn() }
func P42(cur realm) { other.Mix().SetIn() }
func P43(cur realm) { other.Keep(cross(cur), mine); other.Kept().SetIn() }
func R44(cur realm) { boxes.Pair().SetOwn() }
func R45(cur realm) { other.Mix().Peek() }
func P46(cur realm) { p := pr; p.SetIn() }
func P47(cur realm) { for i := 0; i < 1; i++ { pr.SetIn() } }
func P48(cur realm) { if pr.Peek() > 0 { pr.SetIn() } }
func P49(cur realm) { GetOut().SetIn() }
func P50(cur realm) { out.SetIn(); _ = GetOut() }
func R51(cur realm) { outok.SetIn(); _ = GetOK() }
func R52(cur realm) { out.SetOwn(); _ = GetOut() }
func R53(cur realm) { GetOK().SetIn() }
func P54(cur realm) { outsl.Set(); _ = GetSl() }
func R55(cur realm) { p := hold.Pair{B: &hold.Box{}}; p.SetIn() }
func P56(cur realm) { hold.Fill(boxes.Ints()) }
func P57(cur realm) { hold.FillB(boxes.Bs()) }
func P58(cur realm) { hold.App(boxes.Ints()) }
func P59(cur realm) { hold.PutM(boxes.Mp()) }
func P60(cur realm) { hold.Del(boxes.Mp()) }
func P61(cur realm) { hold.Cp(boxes.Ints()) }
func P62(cur realm) { mine.Take(boxes.Get()) }
func P64(cur realm) { r := &hold.Raw{Bs: boxes.Ints()[:1]}; r.Set() }
func P65(cur realm) { r := &hold.Raw{Bs: boxes.Ints()}; r.Set() }
func R66(cur realm) { r := &hold.Raw{Bs: []int{1}}; r.Set() }
func P67(cur realm) { p := &hold.Pair{B: boxes.Get()}; p.SetIn() }
func P68(cur realm) { p := &hold.Pair{}; p.Swap(boxes.Get()); p.SetIn() }
func R69(cur realm) { p := &hold.Pair{B: &hold.Box{}}; p.SetIn() }
func P70(cur realm) { f := pr.SetIn; f() }
func P71(cur realm) { defer pr.SetIn() }
func P72(cur realm) { hold.Any(boxes.Get()) }
func P73(cur realm) { pr.Later()() }
func P74(cur realm) { pr.Loop() }
func P75(cur realm) { pr.ViaGive() }
func P76(cur realm) { pr.Zero() }
func P77(cur realm) { pr.Multi() }
func P78(cur realm) { g := &hold.Grid{G: [][]int{boxes.Ints()}}; g.Set() }
func P79(cur realm) { s := &hold.MS{M: map[string][]int{"a": boxes.Ints()}}; s.Set() }
func P81(cur realm) { pr.Copy() }
func P82(cur realm) { pr.Ptr() }
func P83(cur realm) { pr.Addr() }
func R84(cur realm) { hold.Fill([]int{1, 2}) }
func P85(cur realm) { hold.App(boxes.Ints()[:0]) }
func P86(cur realm) { hold.Fill(boxes.R().Bs) }
func P87(cur realm) { hold.SetPair(boxes.N().P) }
func P88(cur realm) { hold.Fill(raw.Bs) }
func P89(cur realm) { hold.Fill(raw.Bs[:1]) }
func P90(cur realm) { x := raw.Bs; hold.App(x) }
