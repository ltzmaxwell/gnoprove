package byteany

// @ requires s == "a"
// @ ensures result == s[0]+1
func F(s string) any { return int(s[0]) + 1 }
