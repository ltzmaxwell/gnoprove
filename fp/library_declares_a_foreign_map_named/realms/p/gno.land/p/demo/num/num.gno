package num

type M map[int]int

func Take(m map[int]int) int {
	var n M = m
	return len(n)
}
