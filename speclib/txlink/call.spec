// Contracts for gno.land/p/moul/txlink/v0.Realm.Call, which formats a Gno
// transaction help URL (`<prefix>$help&func=<fn>...`) without mutating its
// key-value arguments slice.
assume func (r txlink.Realm) Call(fn string, args []string) string
  requires readsAll(args, 1/4)
  ensures  readsAll(args, 1/4)
  ensures  len(result) >= 11 + len(fn)
