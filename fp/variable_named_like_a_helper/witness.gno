package variablenamedlikeahelper

var strLt = func(a, b string) bool { return false }

// @ ensures result == strLt(a, b)
func F(a, b string) bool { return a < b }
