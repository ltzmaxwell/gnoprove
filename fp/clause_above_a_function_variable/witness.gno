package caafv

// @ ensures result == 5
var f = func() int { return 7 }

func G() int { return f() }
