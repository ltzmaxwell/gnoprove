package rawrequiresoninit

import "strconv"

// @ use "std/strconv"

// @ invariant total >= 0
var total int

// @ raw requires |strconv_Itoa(-5)| == 4
func init() { total = len(strconv.Itoa(-5)) - 4 }

// @ ensures result >= 0
func F() int { return total }
