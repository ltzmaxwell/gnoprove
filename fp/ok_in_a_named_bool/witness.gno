package oinb173

type Flag bool

// @ ensures result == 2
func Kind() int {
	var f Flag
	_, f = map[int]int{}[1]
	switch any(f).(type) {
	case bool:
		return 1
	}
	return 2
}

// @ ensures result == 7
func F() int {
	m := map[int]int{1: 1}
	names := map[Flag]int{true: 7}
	var f Flag
	_, f = m[1]
	return names[f]
}
