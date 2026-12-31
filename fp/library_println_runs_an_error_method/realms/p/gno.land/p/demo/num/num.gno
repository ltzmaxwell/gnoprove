package num

type Box struct{ N int }

type E struct{ B *Box }

func (e *E) Error() string {
	e.B.N = 5
	return ""
}

func Show(e *E) { println(e) }
