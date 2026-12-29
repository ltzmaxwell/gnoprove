// PKGPATH: gno.land/r/demo/rulespace
package rulespace

import "gno.land/p/demo/spacebox"

var box = &spacebox.Box{N: 0}

// @ invariant owns(box . N) && box . N == 0

func Give() *spacebox.Box { return box }

// @ ensures result == 0
func Read(cur realm) int { return box.N }
