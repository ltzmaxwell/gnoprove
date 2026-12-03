package paths2

type T struct{ n int }
type P *T

// @ ensures result
func AppendEq() bool {
	t := &T{}
	var p P = t
	var s []any
	s = append(s, t)
	s = append(s, p)
	return s[0] == s[1]
}
