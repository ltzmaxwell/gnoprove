package h

// Contract-less foreign functions that write through the shapes a caller can
// hand them. Each body names what the real VM does after the call.

type T struct {
	X int
}

type F struct {
	X float64
}

func Set(p *T) { p.X = 7 }

func MaybeSet(p *T) {
	if p != nil {
		p.X = 7
	}
}

func SetPtrPtr(p **T) { (**p).X = 7 }

type Holder struct {
	P *T
}

type SH struct {
	S []int
}

type W struct {
	P *T
	S []int
	M map[string]int
}

func SetViaHolder(v Holder) { v.P.X = 7 }

func SetViaIface(x any) { x.(*T).X = 7 }

func SetSlicePtr(ps []*T) { ps[0].X = 7 }

func SetMapPtr(ms map[string]*T) { ms["k"].X = 7 }

func SetSlice(s []int) { s[0] = 7 }

func SetSliceHeader(p *[]int) { (*p)[0] = 7 }

func SetMap(m map[string]int) { m["k"] = 7 }

func SetInt(p *int) { *p = 7 }

func SetFloat(p *float64) { *p = 7.0 }

func SetArray(p *[2]int) { p[0] = 7 }

func SetVariadicPtr(ps ...*T) {
	if len(ps) > 0 {
		ps[0].X = 7
	}
}

func SetVariadicInt(xs ...int) {
	if len(xs) > 0 {
		xs[0] = 7
	}
}

func MakeT() *T { return &T{} }

func Pad() (int, *T) { return 1, &T{} }

func Pair(p *T) (int, *T) { return 1, p }

func SetSecond(i int, p *T) { p.X = i + 7 }

func SetViaSliceHolder(v SH) { v.S[0] = 7 }

func SetSliceField(w *W) { w.S[0] = 7 }

func SetMapField(w *W) { w.M["k"] = 7 }

func SetPtrField(w *W) { w.P.X = 7 }

func ReadHolder(v Holder) int { return 1 }

func SetPair(p *T) (int, int) { p.X = 7; return 1, 2 }

func ReturnSet(p *T) int { p.X = 7; return 1 }

func LenOf(s []int) int { return len(s) }

func MapLen(m map[string]int) int { return len(m) }

func TouchW(w *W) {
	if w.P != nil {
		w.P.X = 7
	}
}
