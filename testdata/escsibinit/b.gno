package escsibinit

func use(f func() int) {}

// An escape in a sibling file's init, before the invariant is established:
// refused by name.
func init() { use(get) }
