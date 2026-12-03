package r

// @ raw ensures r >= 0
// @ /* c */ ensures r == 7 || len("/*abc*/") == 1
func N1() (r int) { return 1 }
