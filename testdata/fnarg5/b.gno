package fnarg5

// helper has no contract: it calls f.
func helper(f func()) { f() }
