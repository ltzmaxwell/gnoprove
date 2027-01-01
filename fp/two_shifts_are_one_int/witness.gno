package tsaoi

// @ ensures result <= 127
func F(j int) uint8 { return uint8((1<<j + 1<<j) / 2) }
