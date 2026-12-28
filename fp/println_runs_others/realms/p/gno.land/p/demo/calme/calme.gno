package calme

type E struct{ F func() }

func (v E) Error() string {
	defer func() { recover() }()
	v.F()
	return "e"
}

type S struct{ F func() }

func (v S) String() string {
	defer func() { recover() }()
	v.F()
	return "s"
}
