// PKGPATH: gno.land/p/demo/svmit
package svmit

type T struct{ n int }

var def = &T{}

// @ ensures result != nil && acc(result.n)
func (t *T) fresh() *T { return &T{} }

// @ ensures result == 5
func F() int {
	p := def.fresh()
	p.n = 5
	return p.n
}
