// fix reaches mux through a slice it was appended to, not as a direct argument: mux holds a
// function value of this package all the same, so router.Render may run it
// and owes the invariant (assert, havoc, assume in the .vpr).
// @ invariant a == b
package escroute2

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
	hs := []mux.HandlerFunc{}
	hs = append(hs, fix)
	router.HandleFunc("", hs[0])
	out := router.Render(path)
	return out
}
