package variablenamedlikeaghost

/*@
pure func limit() int { 10 }
@*/

var limit = func() int { return 50 }

// @ ensures result == limit()
func F() int { return 10 }
