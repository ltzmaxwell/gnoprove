// PKGPATH: gno.land/r/demo/pinpath
package pinpath

import (
	"gno.land/p/demo/hook"
	"gno.land/r/demo/p/cfg"
)

// @ requires h != nil
// @ ensures result == 0
func F(h hook.H) int {
	a := cfg.N
	h.Run()
	return cfg.N - a
}
