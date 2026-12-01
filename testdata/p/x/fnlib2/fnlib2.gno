package fnlib2

type H struct{ F func() }

func TakeH(h H)                      { h.F() }
func TakeSlice(fs []func())          { fs[0]() }
func TakeMap(m map[string]func())    { m["k"]() }

// R keeps functions in its fields, like a router.
type R struct{ fs []func() }

func NewR() *R            { return &R{} }
func (r *R) Add(f func()) { r.fs = append(r.fs, f) }
func (r *R) Serve()       { for _, f := range r.fs { f() } }
