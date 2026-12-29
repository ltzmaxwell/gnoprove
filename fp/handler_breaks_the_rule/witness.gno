// PKGPATH: gno.land/r/demo/hbtr188
package hbtr188

import "gno.land/p/nt/mux/v0"

// @ use "mux/router"

// @ invariant total == 0
var total int

func five(res *mux.ResponseWriter, req *mux.Request) { total = 5 }

type h struct{}

func (h) five(res *mux.ResponseWriter, req *mux.Request) { total = 5 }

// @ ensures result == 0
func Named() int {
	router := mux.NewRouter()
	router.HandleFunc("", five)
	router.Render("")
	n := total
	total = 0
	return n
}

// @ ensures result == 0
func Literal() int {
	router := mux.NewRouter()
	router.HandleFunc("", func(res *mux.ResponseWriter, req *mux.Request) { total = 5 })
	router.Render("")
	n := total
	total = 0
	return n
}

// @ ensures result == 0
func Method() int {
	router := mux.NewRouter()
	router.HandleFunc("", h{}.five)
	router.Render("")
	n := total
	total = 0
	return n
}
