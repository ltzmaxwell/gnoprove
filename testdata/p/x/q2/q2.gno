package q2

type T struct {
	X int
}

func SetMany(xs ...any) {
	if len(xs) > 0 {
		xs[0].(*T).X = 7
	}
}

func SetTwo(a any, b int) { a.(*T).X = 7 }

func PairOf(p *T) (any, int) { return p, 1 }
