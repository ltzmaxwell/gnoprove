package sloarz

/*@
contract Five() int
  ensures result == 5
@*/

func F() (
	// @ slot Five
	f func() int,
) {
	return func() int { return 7 }
}
