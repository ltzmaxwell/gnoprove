// What the model takes on trust about an address.

assume pure func (a address) IsValid() bool
  nopanic

// An address is its own string: the model makes string(a) and a.String()
// the same key, which is what lets a balance be named either way.
assume pure func (a address) String() string
  nopanic
  ensures result == a
