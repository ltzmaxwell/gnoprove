//go:build runcheck

package runcheck

import (
	"math/big"
)

// Kind of a recorded value.
type Kind int

const (
	KOther Kind = iota // not read: the runner treats it as unknown
	KNil
	KInt
	KBool
	KStr
	KPtr
	KSlice
	KArray
	KStruct
	KMap
	KFunc
)

// Val is one VM value as recorded. Id is the identity of the object behind it:
// two values with one Id are one object to the VM.
type Val struct {
	K             Kind
	T             any // gnolang.Type
	I             *big.Int
	B             bool
	S             string
	Id            any
	Cell          any // the heap cell of a variable whose address is taken
	Off, Len, Cap int
}

// Place is where a value sits: element, field or variable I of Base.
type Place struct {
	Base any
	I    int
}

// Obj is one object: fields, elements, one cell, or key, value, key, value, …
type Obj struct {
	T any // of a struct, a map; the element type of an array
	F []Val
}

// Snap is what one function could reach at one moment.
type Snap struct {
	Objs            map[any]*Obj
	Locals, Globals map[string]Val
	Twice           map[string]bool // names two open blocks declare
	At              map[string]Place
	Static          map[string]any // declared types, by name
	Own             map[any]Place  // where a struct or array value sits
	Rlm             map[any]string // the realm an object was made under, by the VM's record
	idx             map[any]*entry
}

// Canon names a place by the way to it from its outermost holder: the VM puts
// a new struct in place on assignment, the place stays the same.
func (s *Snap) Canon(id any) any {
	switch p := id.(type) {
	case Place:
		return Place{s.Canon(p.Base), p.I}
	default:
		if o, ok := s.Own[id]; ok {
			return s.Canon(o)
		}
	}
	return id
}

// Kid is a call made directly by a recorded run, with the state it left.
type Kid struct {
	Pkg, Fn string
	Act     *Act // nil when not recorded
	After   *Snap
	Res     []Val
	ResT    []any
	Defer   bool
	Native  bool // of the VM itself: len, append, …
	More    int  // values that an append puts in after its first
}

// Act is one recorded run of a function.
type Act struct {
	Pkg, Fn  string
	Line     int
	Params   []string // receiver first
	In, Out  *Snap
	Kids     []*Kid
	Res      []Val
	ResT     []any
	Done     bool // it returned
	Panicked bool
	Why      string // what it panicked with, if seen
	Cut      bool   // past a limit: not to be judged
	Parent   *Act
	Start    bool   // a package's start: its first values, then its init functions
	Rlm      string // the realm the run makes its objects under
}
