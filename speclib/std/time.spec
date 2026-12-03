// The standard time package: immutable Time value comparisons and queries.
// Every clause is restated in oracle/time and run on the GnoVM.

assume func time.Now() time.Time

assume pure func (t time.Time) Before(u time.Time) bool
  ensures t == u ==> !result

assume pure func (t time.Time) After(u time.Time) bool
  ensures t == u ==> !result

assume pure func (t time.Time) Equal(u time.Time) bool
  ensures t == u ==> result

assume pure func (t time.Time) IsZero() bool

assume pure func (t time.Time) Unix() int64
