package escsib

// Take returns the method value: breaks escapes from this file.
func Take(t *T) func() { return t.breaks }
