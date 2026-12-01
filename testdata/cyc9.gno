package cyc9

// A self-referring struct VALUE argument behind a function-value call: the
// copy shares its pointer field's chain (C42, structValueReach).
type T struct {
	L *T
	V int
}

// @ ensures result == 1
func W(cb func(T)) int {
	n4 := &T{V: 1}
	n3 := &T{L: n4}
	n2 := &T{L: n3}
	n1 := &T{L: n2}
	cb(T{L: n1}) // e.g. t.L.L.L.L.V = 99
	return n4.V
}
