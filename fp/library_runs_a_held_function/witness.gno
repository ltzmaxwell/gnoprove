package lrahf153

// @ use "mux/router"

import "gno.land/p/nt/mux/v0"

var hit int

func Bump() { hit = 7 }

// @ requires r != nil
// @ ensures  result == 0
func Look(r *mux.Router, path string) int {
	hit = 0
	r.Render(path)
	return hit
}
