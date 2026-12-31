package calm

// V runs F and stops its panic.
type V struct{ F func() }

func (v V) Run() {
	defer func() { _ = recover() }()
	v.F()
}
