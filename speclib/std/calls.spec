// Stdlib calls a realm makes that call nothing of the realm's back: stated
// as library calls with a contract, so a function value of the realm made an
// interface elsewhere does not make them doors back in. Beyond that they
// promise nothing but what is written. oracle/calls runs each on the VM.

assume func (b *strings.Builder) Grow(n int)

assume func (b *strings.Builder) WriteByte(c byte) error
  ensures result == nil

assume func (b *strings.Builder) String() string

assume func (re *regexp.Regexp) MatchString(s string) bool

assume func chain.Emit(typ string, attrs ...string)

// The chain's height and id are fixed for a transaction.
assume pure func runtime.ChainHeight() int64
  ensures result >= 0

assume pure func runtime.ChainID() string

// A realm value's String names it; the VM implements realm, no package does.
assume func (r realm) String() string
