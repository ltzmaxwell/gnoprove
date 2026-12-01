package rb

// N is mutable state another package reads through ReadN.
var N int

func ReadN() int { return N }
func Bump()      { N++ }
