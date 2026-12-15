// Client contracts for gno.land/p/nt/ufmt/v0 formatting helpers.
// ufmt.Errorf always returns a non-nil error and mutates no realm state.

assume func ufmt.Sprintf(format string, a ...any) string
assume func ufmt.Errorf(format string, a ...any) error
