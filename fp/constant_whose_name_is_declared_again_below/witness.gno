package constantwhosenameisdeclaredagainbelow

const s = "ab"

// F puts the constant s in an interface and asks for a string.
// @ ensures result
func F() bool {
	_, ok := any(s).(string)
	s := "x"
	_ = s
	return ok
}
