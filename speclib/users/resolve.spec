// Opt-in contracts for gno.land/r/sys/users resolution and UserData getters
// used by realms resolving registered usernames (r/sys/names, r/sys/namereg/v0).
assume func users.ResolveName(name string) (*users.UserData, bool)
  ensures result0 != nil ==> acc(result0.addr, wildcard) && acc(result0.username, wildcard) && acc(result0.deleted, wildcard)

assume func users.ResolveAddress(addr address) *users.UserData
  ensures result != nil ==> acc(result.addr, wildcard) && acc(result.username, wildcard) && acc(result.deleted, wildcard)

assume func users.ResolveAny(input string) (*users.UserData, bool)
  ensures result0 != nil ==> acc(result0.addr, wildcard) && acc(result0.username, wildcard) && acc(result0.deleted, wildcard)

assume pure func (u users.UserData) RenderLink(text string) string
  ensures len(result) >= 0

assume pure func users.Canonicalize(s string) string
  ensures len(result) >= 0

assume pure func (u users.UserData) Addr() address
  ensures result == u.addr

assume pure func (u users.UserData) Name() string
  ensures result == u.username

assume func users.RegisterUser(cur realm, name string, addr address) error
  ensures true

assume func users.RegisterUserIgnoreCanonical(cur realm, name string, addr address) error
  ensures true
