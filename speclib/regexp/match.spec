// Standard regexp contracts (pure compilation & matching, zero heap side effects).
// Every clause is restated in oracle/regexp and run on the real GnoVM.

assume func regexp.Compile(expr string) (*regexp.Regexp, error)
  ensures result1 == nil ==> result0 != nil

assume func regexp.MustCompile(str string) *regexp.Regexp
  ensures result != nil

assume pure func (re *regexp.Regexp) MatchString(s string) bool
  requires re != nil
  ensures  true

assume pure func (re *regexp.Regexp) String() string
  requires re != nil
  ensures  len(result) >= 0
