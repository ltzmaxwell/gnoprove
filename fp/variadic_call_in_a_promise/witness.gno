package gathered

// @ pure
// @ requires reads(xs)
func Cnt(xs ...any) int { return len(xs) }

// @ preserves reads(a)
// @ ensures result == Cnt(a)
func F(a []any) int { return len(a) }
