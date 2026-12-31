package num

type R struct{ F func() }

func (r R) Run() {
	defer func() { recover() }()
	r.F()
}

type S struct{ f func() }

func New(f func()) *S { return &S{f} }

type Fn func()

func (s *S) Go(f Fn) {
	f = R{s.f}.Run
	f()
}
