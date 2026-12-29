// PKGPATH: gno.land/r/demo/rulestar
package rulestar

import "gno.land/p/demo/starbox"

var box = &starbox.Box{N: 0}

// @ invariant owns((*box).N) && (*box).N == 0

func Give() *starbox.Box { return box }

// @ ensures result == 0
func Read(cur realm) int { return box.N }
