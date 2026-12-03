package paths2

type T struct{ n int }
type P *T

// @ ensures result
func MapKey() bool {
	t := &T{}
	var p P = t
	m := map[any]int{}
	m[t] = 1
	m[p] = 2
	return m[t] == 2
}
