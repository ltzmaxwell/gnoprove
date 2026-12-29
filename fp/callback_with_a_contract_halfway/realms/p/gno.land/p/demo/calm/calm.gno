package calm

type V struct{ F func() }

func (v V) Run() {
	defer func() { recover() }()
	v.F()
}
