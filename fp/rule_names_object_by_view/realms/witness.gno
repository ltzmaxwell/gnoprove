// PKGPATH: gno.land/r/demo/ruleview
package ruleview

import "gno.land/p/demo/viewbox"

var boxes = []*viewbox.Box{&viewbox.Box{N: 0}}

// @ invariant ownsAll(boxes) && len(boxes) == 1 && (forall k int :: {view(boxes)[k]} 0 <= k && k < len(boxes) ==> view(boxes)[k] != nil && owns(view(boxes)[k].N)) && (forall k int :: {view(boxes)[k]} 0 <= k && k < len(boxes) ==> view(boxes)[k].N == 0)

func Give() *viewbox.Box { return boxes[0] }

// @ ensures result == 0
func Read(cur realm) int {
	// @ assert view(boxes)[0] != nil
	b := boxes[0]
	return b.N
}
