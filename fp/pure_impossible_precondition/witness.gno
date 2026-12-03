package purefp

// A `// @ pure` function's impossible precondition is never probed by the
// vacuity pass, so its ensures is vacuously proved.
// @ pure
// @ requires false
// @ ensures result == 42
func P(x int) int { return x + 1 }
