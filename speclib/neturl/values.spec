// Opt-in contracts for net/url.Values, net/url.URL, and url.ParseQuery used by
// URL-building packages (p/moul/txlink/v0, p/moul/realmpath/v0, r/gnoland/coins,
// p/samcrew/tablesort/v0).
// Every clause is restated in oracle/neturl and run on the real GnoVM.
assume func url.Parse(rawURL string) (*url.URL, error)

assume func url.ParseQuery(query string) (url.Values, error)

assume func (u *url.URL) Query() url.Values
  requires u != nil
  ensures  result != nil && acc(result)

assume func (u *url.URL) String() string
  requires u != nil
  ensures  len(result) >= 0

assume func (v url.Values) Get(key string) string
  ensures len(result) >= 0

assume func (v url.Values) Set(key string, value string)
  requires v != nil && acc(v)
  ensures  acc(v)

assume func (v url.Values) Del(key string)
  requires v != nil && acc(v)
  ensures  acc(v)

// It appends: a value list with room left is written in place.
assume func (v url.Values) Add(key string, value string)
  mutates
  requires v != nil && acc(v)
  ensures  acc(v)

assume func (v url.Values) Encode() string
  ensures len(result) >= 0

assume pure func url.QueryEscape(s string) string
  ensures len(result) >= len(s)
