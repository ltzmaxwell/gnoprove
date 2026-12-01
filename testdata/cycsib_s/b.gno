package cycsib_s

type T struct {
	Kids []*T
	V    int
}

func Set(t *T) { t.Kids[0].Kids[0].Kids[0].V = 99 }
