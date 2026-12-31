package num

import "gno.land/p/nt/avl/v0"

type E struct{ T *avl.Tree }

func (e *E) Error() string {
	e.T.Set("a", "x")
	return ""
}
