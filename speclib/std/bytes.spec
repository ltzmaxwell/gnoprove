// Core bytes.Buffer and bytes slice helpers; every clause is restated in
// oracle/bytes and run on the real GnoVM.
// `mutates`: a buffer writes into the slice NewBuffer was given.

assume func (b *bytes.Buffer) WriteString(s string) (int, error)
  mutates
  ensures result0 == len(s) && result1 == nil

assume func (b *bytes.Buffer) WriteByte(c byte) error
  mutates
  ensures result == nil

assume func (b *bytes.Buffer) WriteRune(r rune) (int, error)
  mutates
  ensures result0 >= 1 && result1 == nil

assume func (b *bytes.Buffer) Len() int
  ensures result >= 0

assume func (b *bytes.Buffer) String() string
  ensures len(result) >= 0

assume func (b *bytes.Buffer) Reset()
  ensures true

assume func (b *bytes.Buffer) Grow(n int)
  mutates
  ensures true

assume func bytes.NewBufferString(s string) *bytes.Buffer
  ensures result != nil

assume func bytes.Equal(a []byte, b []byte) bool
  ensures true

assume func bytes.Compare(a []byte, b []byte) int
  ensures result == -1 || result == 0 || result == 1

assume func bytes.Contains(b []byte, subslice []byte) bool
  ensures true

assume func bytes.HasPrefix(s []byte, prefix []byte) bool
  ensures true

assume func bytes.HasSuffix(s []byte, suffix []byte) bool
  ensures true
