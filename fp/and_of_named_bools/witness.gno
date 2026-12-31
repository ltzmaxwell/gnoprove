package namedand

type Flag bool

// @ ensures result == (f && g)
func F(f, g Flag) any { return bool(f && g) }
