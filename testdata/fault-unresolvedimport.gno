package unresolved

import "gno.land/r/nowhere/atall"

// atall exists under no root, so nothing declares Register or Limit: both
// are refused, not translated as a call to or a read of nothing.
func Join(n int) int {
	atall.Register(n)
	return n + atall.Limit
}
