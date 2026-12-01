package private

type In struct {
	P *T
}

type Inner struct {
	N int
}

func (i *Inner) Keep() { i.N++ }

func (i Inner) Get() int { return i.N }

type T struct {
	X   int
	S   string
	Arr [2]int
	Pt  [2]Inner
	A   [1]*T
	In  In
	F   Inner
	Sl  []int
	M   map[int]int
	Fn  func()
	Any interface{}
}

func (p *T) M1() int { return p.X }

var sink *T
var sinkInt *int

func use(p *T) {}

func useInt(x int) {}

// ---- private

func privRef() int {
	p := &T{}
	p.X = 1
	p.X += 2
	p.X++
	return p.X
}

func privNew() int {
	p := new(T)
	p.S = "a"
	return len(p.S)
}

func privVar() int {
	var p T
	p.X = 3
	return p.X
}

func privLit() int {
	p := T{X: 1}
	if p.X > 0 {
		return p.X
	}
	return 0
}

func privNil() bool {
	p := &T{}
	return p != nil && nil != p
}

func privScalarArray() int {
	p := &T{}
	p.Arr = [2]int{1, 2}
	q := p.Arr
	return q[0]
}

func privStructValueField() int {
	p := &T{}
	p.Pt = [2]Inner{}
	p.F = Inner{N: 2}
	useInt(p.X)
	return p.X
}

func privBasic() int {
	x := 0
	x = x + 1
	x++
	useInt(x)
	return x
}

func privBasicVar() int {
	var n int
	for i := 0; i < 3; i++ {
		n += i
	}
	return n
}

func privShadow(q *T) int {
	{
		p := &T{}
		p.X = 1
	}
	{
		p := q
		p.X = 2
	}
	return 0
}

// ---- not private

func npArg() {
	p := &T{}
	use(p)
}

func npRecv() int {
	p := &T{}
	return p.M1()
}

func npAssign() {
	p := &T{}
	q := p
	q.X = 1
}

func npStore() {
	p := &T{}
	sink = p
}

func npStoreField() {
	p := &T{}
	x := &T{}
	x.A[0] = p
}

func npStoreSlice(s []*T) {
	p := &T{}
	s[0] = p
}

func npStoreLit() {
	p := &T{}
	q := In{P: p}
	_ = q
}

func npReturn() *T {
	p := &T{}
	return p
}

func npCapture() int {
	p := &T{}
	f := func() int { return p.X }
	return f()
}

func npAddr() {
	p := T{}
	q := &p
	_ = q
}

func npAddrField() {
	p := &T{}
	sinkInt = &p.X
}

func npAddrElem() {
	p := &T{}
	sinkInt = &p.Arr[0]
}

func npPtrMethodOnValueField() {
	p := &T{}
	p.F.Keep()
}

func npMethodValue() {
	p := &T{}
	f := p.M1
	_ = f
}

func npFieldMethodValue() {
	p := &T{}
	f := p.F.Get
	_ = f
}

func npSliceArrayField() {
	p := &T{}
	s := p.Arr[:]
	_ = s
}

func npRangeField() int {
	p := &T{}
	n := 0
	for _, v := range p.Arr {
		n += v
	}
	return n
}

func npDeref() T {
	p := &T{}
	return *p
}

func npDerefWrite() {
	p := &T{}
	*p = T{}
}

func npDeepPath() int {
	p := &T{}
	return p.F.N
}

func npIndexPath() int {
	p := &T{}
	return p.Arr[0]
}

func npRefField() {
	p := &T{}
	q := &T{}
	p.A = [1]*T{q}
	p.A[0].X = 1
}

func npRefFieldIn() {
	p := &T{}
	q := &T{}
	p.In = In{P: q}
}

func npSliceField() int {
	p := &T{}
	return len(p.Sl)
}

func npComparePtr(q *T) bool {
	p := &T{}
	return p == q
}

func npReassign() {
	p := &T{}
	p = &T{}
	p.X = 1
}

func npConvert() interface{} {
	p := &T{}
	return interface{}(p)
}

func npNotAlloc(q *T) int {
	p := q
	return p.X
}

func npBasicAddr() int {
	x := 1
	sinkInt = &x
	return x
}

func npBasicCapture() int {
	x := 1
	f := func() { x++ }
	f()
	return x
}

func npLitOnlyReads() int {
	p := &T{}
	p.X = 1
	f := func() int { return p.X }
	return f()
}

func npParam(p *T) int {
	p.X = 1
	return p.X
}

func npInterfaceField() {
	p := &T{}
	p.Any = 1
}

func npFuncField() {
	p := &T{}
	p.Fn = nil
}

func npTypeAssert() {
	var p interface{}
	p = 1
	_ = p.(int)
}
