package counter

// @ requires counter < 9223372036854775807
// @ ensures  counter == old(counter) + 1 && result == counter
func Increment(_ realm) int

// @ ensures len(result) >= 0
func Render(_ string) string
