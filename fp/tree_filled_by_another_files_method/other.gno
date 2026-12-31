package treefilledbyanotherfilesmethod

import (
	"gno.land/p/nt/avl/v0"
)

type W struct{ *avl.Tree }

func (w *W) fill() { w.Set("a", "x") }
