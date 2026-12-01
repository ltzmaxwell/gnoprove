package frozenreader

var count int

// Count only reads this package's state: no refusal.
func Count() int { return count }

// Plus reads it too, through a call: still no write.
func Plus(n int) int { return Count() + n }
