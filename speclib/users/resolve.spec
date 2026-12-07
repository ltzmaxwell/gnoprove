// Opt-in contracts for gno.land/r/sys/users.ResolveName and UserData.Addr used
// by realms resolving registered usernames (r/sys/names, etc.).
assume func users.ResolveName(name string) (*users.UserData, bool)
  ensures result0 != nil ==> acc(result0.addr, wildcard) && acc(result0.username, wildcard) && acc(result0.deleted, wildcard)

assume pure func (u users.UserData) Addr() address
  ensures result == u.addr
