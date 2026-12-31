package runeconst

// @ ensures result == 4294836225
func F() int { return '\uffff' * '\uffff' }
