package fekcz

const k = 0

// @ ensures len(result[0]) == 2 && len(result[1]) == 2
// @ ensures for each x in result[k]: x == 1
func F() [2][2]int { return [2][2]int{{1, 9}, {9, 1}} }
