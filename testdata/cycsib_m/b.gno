package cycsib_m

type T struct {
	Next map[string]*T
	V    int
}

func Set(t *T) { t.Next["a"].Next["a"].Next["a"].V = 99 }
