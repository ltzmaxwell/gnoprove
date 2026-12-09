// Pure string/error formatting helpers from gno.land/p/nt/ufmt/v0.
// Inert only at call sites whose actual arguments are Go basic values or
// builtin address (no user-defined Stringer/error types that could re-enter).

assume func ufmt.Sprintf(format string, a ...any) string
assume func ufmt.Errorf(format string, a ...any) error
