package storedcopybox

type B struct{ N int }

type S struct {
	B B
	A [2]B
}

type T S

// One variable a shape: none of them has been read before its shape runs.
var a, b, c, d, e, f, g, h, i, j, k, l, m S

var (
	in  = []S{{}}
	arr [2]S
	mp  = map[string]S{"k": {}}
	box any = S{}
	p   = &S{}
)

func (s S) set() { s.B.N, s.A[1].N = 9, 9 }

func set(s S) { s.B.N, s.A[1].N = 9, 9 }

func get(s *S) S { return *s }

func late() (r S) {
	defer func() { r.B.N, r.A[1].N = 9, 9 }()
	return e
}

func sum(s S) int { return s.B.N + s.A[1].N }

func Assign(cur realm) int { x := a; x.B.N, x.A[1].N = 9, 9; return sum(a) }

func Var(cur realm) int { var x S = b; x.B.N, x.A[1].N = 9, 9; return sum(b) }

func Arg(cur realm) int { set(c); return sum(c) }

func Recv(cur realm) int { d.set(); return sum(d) }

func Late(cur realm) int { late(); return sum(e) }

func Result(cur realm) int { x := get(&f); x.B.N, x.A[1].N = 9, 9; return sum(f) }

func Lit(cur realm) int { x := []S{g}; x[0].B.N, x[0].A[1].N = 9, 9; return sum(g) }

func Conv(cur realm) int { x := T(h); x.B.N, x.A[1].N = 9, 9; return sum(h) }

func Any(cur realm) int { var x any = i; y := x.(S); y.B.N, y.A[1].N = 9, 9; return sum(i) }

func Append(cur realm) int { x := append([]S(nil), j); x[0].B.N, x[0].A[1].N = 9, 9; return sum(j) }

func Method(cur realm) int { fn := k.set; fn(); return sum(k) }

func Captured(cur realm) int {
	x := l
	func() { x.B.N, x.A[1].N = 9, 9 }()
	return sum(l)
}

func Inner(cur realm) int { x := m.A; x[1].N = 9; return sum(m) }

func Range(cur realm) int {
	for _, x := range in {
		x.B.N, x.A[1].N = 9, 9
	}
	return sum(in[0])
}

func RangeArray(cur realm) int {
	for _, x := range arr {
		x.B.N, x.A[1].N = 9, 9
	}
	return sum(arr[0]) + sum(arr[1])
}

func Map(cur realm) int { x := mp["k"]; x.B.N, x.A[1].N = 9, 9; return sum(mp["k"]) }

func Box(cur realm) int { x := box.(S); x.B.N, x.A[1].N = 9, 9; return sum(box.(S)) }

func Pointer(cur realm) int { x := *p; x.B.N, x.A[1].N = 9, 9; return sum(*p) }
