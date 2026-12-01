package valueonly

// ID is a named string: a value a pure term may be a function of.
type ID string

// @ pure
func (i ID) String() string { return string(i) }
