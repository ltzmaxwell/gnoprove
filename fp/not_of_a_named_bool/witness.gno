package namednot

type Flag bool

// @ ensures result == !f
func F(f Flag) any { return bool(!f) }
