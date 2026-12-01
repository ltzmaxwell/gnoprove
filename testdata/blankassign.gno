package blankassign

// @ ensures res0 == "a" && res1 == 1
func pair() (string, int) { return "a", 1 }

// @ ensures res0 == "a"
func keep(_ int, s string) string {
	host, _ := pair()
	_ = s
	return host
}
