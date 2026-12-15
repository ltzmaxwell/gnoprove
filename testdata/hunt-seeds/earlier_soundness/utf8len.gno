package early

// @ ensures result == 3
func Utf8Len() int {
	return len("héé")
}
