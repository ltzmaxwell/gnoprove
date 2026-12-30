package chalmadev

type S struct {
	E *int
	p int
}

// Open has exported fields only.
type Open struct{ E *int }

var (
	s *S
	o *Open
)

func init() {
	n := 1
	s = &S{E: &n, p: 1}
}

func Get() *S { return s }

func Put(cur realm, x *S) { s = x }

func PutV(cur realm, x S) { s = &x }

func PutOpen(cur realm, x *Open) { o = x }

func SE() int { return *s.E }

func OpenE() int { return *o.E }
