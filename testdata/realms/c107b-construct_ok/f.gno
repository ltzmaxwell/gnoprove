// PKGPATH: gno.land/r/c107b/constructokv
package constructokv

// Count is a named basic type: a conversion to it allocates no object.
type Count int

// Stringer is an interface: a value of it is boxed, not allocated here.
type Stringer interface{ String() string }
