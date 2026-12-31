package typenamedold

type old uint8

// @ ensures int(result) == int(old(n))
func F(n int) int { return n }
