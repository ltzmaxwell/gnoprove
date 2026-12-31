package num

import (
	"gno.land/p/nt/avl/v0"
)

func mk() *avl.Tree { t := avl.NewTree(); t.Set("a", "x"); return t }

var Src = mk()

type K struct{ T *avl.Tree }

func (k *K) Fill() { for _, *k.T = range []avl.Tree{*Src} { } }
