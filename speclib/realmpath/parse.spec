// Contracts for gno.land/p/moul/realmpath/v0.
// Every clause is restated in oracle/realmpath and run on the real GnoVM.

assume func realmpath.Parse(rawPath string) *realmpath.Request
  ensures result != nil && acc(result.Path, wildcard) && acc(result.Realm, wildcard)
