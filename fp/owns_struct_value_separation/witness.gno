package c

type PQ struct {
	P *int
	Q *int
}

type Outer struct {
	In PQ
	N  int
}

// @ requires owns(v)
// @ ensures result == 1
func Alias(v PQ) (result int) {
	*v.P = 1
	*v.Q = 2
	return *v.P
}

// @ requires owns(o)
// @ ensures result == 1
func AliasNested(o Outer) (result int) {
	*o.In.P = 1
	*o.In.Q = 2
	return *o.In.P
}

// @ requires reads(v)
// @ ensures result == old(*v.P)
func (v PQ) Get() (result int) {
	return *v.P
}
