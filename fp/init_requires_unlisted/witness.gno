package iruz

// @ invariant n >= 1
var n int
var k int

// @ requires k == 7
func init() { n = k }

func Set(x int) { k = x }

// @ ensures result >= 1
func Look() int { return n }
