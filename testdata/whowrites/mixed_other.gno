// PKGPATH: gno.land/r/demo/other
package other

import (
	"gno.land/p/demo/hold"
	"gno.land/r/demo/boxes"
)

var same = &hold.Pair{B: &hold.Box{V: 1}}
var mix = &hold.Pair{B: boxes.Get()}
var kept = &hold.Pair{B: &hold.Box{V: 1}}

func Same() *hold.Pair                 { return same }
func Mix() *hold.Pair                  { return mix }
func Keep(cur realm, b *hold.Box)      { kept = &hold.Pair{B: b} }
func Kept() *hold.Pair                 { return kept }
