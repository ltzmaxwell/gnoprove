package num

type R struct{ F func() }

func (r R) Run() {
	defer func() { recover() }()
	r.F()
}

func Mk(f func()) func() { return R{f}.Run }
