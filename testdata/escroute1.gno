// fix reaches mux through a local alias, not as a direct argument: mux holds a
// function value of this package all the same, so router.Render may run it
// and owes the invariant (assert, havoc, assume in the .vpr).
// @ invariant a == b
package escroute1

import "gno.land/p/nt/mux/v0"

var a, b int

func fix(res *mux.ResponseWriter, req *mux.Request) {
	if a != b {
		a = 1
		b = 2
	}
}

func Route(path string) string {
	router := mux.NewRouter()
	h := fix
	router.HandleFunc("", h)
	out := router.Render(path)
	return out
}
