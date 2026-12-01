package chain

type T struct{ X int }

// Emit is declared package chain, but at a path that is not the stdlib one.
func Emit(p *T) { p.X = 99 }
