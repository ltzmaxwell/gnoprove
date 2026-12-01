package pun

// Immutable is handed out by pointer: the holder may convert it.
type Immutable struct{ Field string }

// Tamper has the same layout: Convert is a type pun the VM rejects.
type Tamper struct{ Field string }

func New() *Immutable { return &Immutable{Field: "x"} }

func Convert(x *Immutable) *Tamper { return (*Tamper)(x) }
