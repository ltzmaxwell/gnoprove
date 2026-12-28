package tnwz

func init() {
	switch x := any(m).(type) {
	case map[string]int:
		x["a"] = 1
	}
}
