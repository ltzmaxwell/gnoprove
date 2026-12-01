package chal

type Inner struct{ N int }

func (i *Inner) Keep() { i.N++ }

type T struct {
	X  int
	F  Inner
	In *Inner
}

type N int

func (n *N) Inc() { *n++ }

var p *T
var sink *T

func touch() {
	if sink != nil {
		sink.X = 99
	}
}

func lineDir() int {
	qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq := 0
	p := &T{}
	p.X = 1
//line a.gno:27:1
	sink = p
//line a.gno:33:1
	touch()
	return p.X + qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq
}

func inlineDir() int {
	qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq := 0
	p := &T{}
	p.X = 1
	sink = /*line a.gno:38:9*/ p /*line a.gno:41:51*/
	touch()
	return p.X + qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq
}

func basicPtrMethod() N {
	x := N(1)
	x.Inc()
	return x
}

func valueFieldMethod() int {
	v := T{}
	v.F.Keep()
	return v.F.N
}

func valueWholeField() int {
	v := T{}
	w := v.F
	w.Keep()
	return v.F.N
}

func rangeCapture() int {
	s := 0
	for i := range 3 {
		defer func() { s += i }()
	}
	return s
}

func keyNamedP() int {
	p := &T{X: 1}
	q := Inner{N: p.X}
	return q.N
}

func nilCmp() bool {
	nil := &T{}
	p := &T{}
	return p == nil
}

type E struct {
	Inner
	Y int
}

func promotedMethod() int {
	v := E{}
	v.Keep()
	return v.Y
}

func promotedField() int {
	v := &E{}
	v.N = 2
	return v.N
}

func nestedClosure() int {
	x := 0
	f := func() func() { return func() { x++ } }
	f()()
	return x
}

func swapAssign() int {
	p := &T{}
	q := &T{}
	p, q = q, p
	return p.X
}

func gotoBack() int {
	n := 0
top:
	p := &T{}
	p.X = n
	n++
	if n < 3 {
		goto top
	}
	return p.X
}

func shadowLit() int {
	p := &T{}
	g := func(p *T) { sink = p }
	g(sink)
	return p.X
}

func shadowAfterUse() int {
	p := &T{}
	{
		sink, p := p, 1
		_ = sink
		_ = p
	}
	return p.X
}

func methodValueBasic() N {
	x := N(0)
	f := x.Inc
	f()
	return x
}

func valueCompare(w T) bool {
	v := T{}
	return v == w
}

func sv1() int {
	p := &T{}
	{
		s, p := p, 1
		_, _ = s, p
	}
	return p.X
}

func sv2() int {
	p := &T{}
	s, q := p, 1
	_, _ = s, q
	return p.X
}

func sv3() int {
	p := &T{}
	sink, q := p, 1
	_ = q
	touch()
	return p.X
}

func sv4() int {
	p := &T{}
	sink = p
	touch()
	return p.X
}

func shadowDefine() int {
	p := &T{}
	p.X = 1
	{
		s, p := p, 0
		sink = s
		_ = p
	}
	touch()
	return p.X
}

func shadowDefineIf() int {
	p := &T{}
	p.X = 1
	if s, p := p, 0; p == 0 {
		sink = s
	}
	touch()
	return p.X
}

func shadowDefineSelf() int {
	p := &T{}
	p.X = 1
	{
		p := p
		sink = p
	}
	touch()
	return p.X
}

// private but for the line directives above
func privElsewhere() int {
	q := &T{}
	q.X = 1
	return q.X
}
