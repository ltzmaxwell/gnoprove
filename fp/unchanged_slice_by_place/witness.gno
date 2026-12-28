package usbp

// @ requires ownsAll(s) && len(s) == 1
// @ ensures  ownsAll(s) && unchanged(s)
func F(s []int) { s[0] = 7 }
