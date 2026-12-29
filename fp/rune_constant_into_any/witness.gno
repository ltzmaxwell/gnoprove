package runeconst

const C = 'a' + 1

// @ ensures result == C
func F() any { return int32(98) }
