package launderpkg

// Immutable is handed out by pointer: the holder may convert it.
type Immutable struct{ Field string }

// Tamper has the same layout and adds a mutator: the type pun the VM rejects.
type Tamper struct{ Field string }

func (t *Tamper) Set(s string) { t.Field = s }

func Convert(x *Immutable) *Tamper { return (*Tamper)(x) }
