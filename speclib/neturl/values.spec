// Opt-in contracts for net/url.Values and url.ParseQuery used by URL-building
// packages (p/moul/txlink/v0, p/moul/realmpath/v0).
assume func url.ParseQuery(query string) (url.Values, error)

assume func (v url.Values) Add(key string, value string)

assume func (v url.Values) Encode() string
  ensures len(result) >= 0
