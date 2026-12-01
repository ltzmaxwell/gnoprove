// A method value of a *T the tree held escapes to a router after Remove may
// have dropped it: (*T).serve is an entry, proved both held and the caller's
// own (the held-or-own split), so it keeps the tree's invariant either way.
package escapeheld

import (
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/mux/v0"
)

// @ use "avl/objects" T

// @ invariant forall k string :: {obj(objs, k)} has(objs, k) ==> obj(objs, k).n >= 0

var objs avl.Tree

type T struct {
	id string
	n  int
}

func (r *T) serve(res *mux.ResponseWriter, req *mux.Request) {
	if r.n < 1000 {
		r.n = r.n + 1
	}
}

func Serve(id, path string) string {
	v := objs.Get(id)
	if v == nil {
		return ""
	}
	o := v.(*T)
	objs.Remove(id)
	h := o.serve
	router := mux.NewRouter()
	router.HandleFunc("", h)
	return router.Render(path)
}
