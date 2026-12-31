package num

import "gno.land/p/nt/avl/v0"

type E struct{ T *avl.Tree }

func (e *E) SetF() func(string, any) bool { return e.T.Set }
