// fix reaches mux through this package's own helper, not as a direct argument: mux holds a
// function value of this package all the same, so router.Render may run it
// and owes the invariant (assert, havoc, assume in the .vpr).
// reg is private and promises no invariant back, so Route cannot assume it
// before Render: a needless failure, kept until the call path is one.
// @ invariant a == b
package escroute4

import "gno.land/p/nt/mux/v0"

var a, b int

func fix(res *mux.ResponseWriter, req *mux.Request) {
	if a != b {
		a = 1
		b = 2
	}
}

func reg(r *mux.Router, f mux.HandlerFunc) { r.HandleFunc("", f) }

func Route(path string) string {
	router := mux.NewRouter()
	reg(router, fix)
	out := router.Render(path)
	return out
}
