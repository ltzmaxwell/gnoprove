package globalread

// N is the package's own mutable state, read by ReadPlus and bumped by Bump.
var N int

func ReadPlus(k int) int { return N + k }
func Bump()              { N++ }
