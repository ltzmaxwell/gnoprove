package blankresult

// A blank parameter beside a blank result, and two blank parameters:
// each needs a name of its own, or Viper sees one `_` declared twice.

// @ ensures found
func lookup(_ int, name string) (_ int64, found bool) {
	if name == "" {
		return 0, true
	}
	return 1, true
}

// @ ensures res0 == 2
func both(_ string, _ string) int {
	return 2
}
