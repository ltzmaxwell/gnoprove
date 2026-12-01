package sugarmap

// There is no map form of for each (no corpus clause quantifies over a
// map), so one is refused by name.

// @ ensures for each v in m: v >= 0
func sugarMapRefused(m map[string]int) {}
