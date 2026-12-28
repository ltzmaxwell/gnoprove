package faultslotexported

// An exported slot can be stored into from another package, where no fit
// is owed, so `// @ slot` on one is refused by name.

/*@
contract Inc(a int) int
  requires a >= 0
  ensures  result > a
@*/

type Box struct {
	// @ slot Inc
	cb func(int) int
}

// @ slot Inc
var Hook func(int) int

func inc(a int) int { return a + 1 }
