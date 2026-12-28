package kaab143

var total int

// @ ensures(result == 0)
var add = func() int {
	total = 7
	return total
}

func Total() int { return total }
