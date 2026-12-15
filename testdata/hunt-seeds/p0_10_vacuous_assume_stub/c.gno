package c

import "strconv"

/*@
assume func strconv.Quote(s string) string
  ensures false
@*/

// @ ensures x > 0 ==> res0 == 42
func F(x int) int {
	if x > 0 {
		strconv.Quote("a")
		return 7
	}
	return 7
}
