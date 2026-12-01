// A p/nt/grc20 token's name and symbol, as a client sees them: NewToken sets
// both and p/nt/grc20 never writes them again, so each is a function of the
// token. No field of a token is written after NewToken, so anyone may read
// them (wildcard). oracle/grc20 runs the assumed clause on the VM.

// The name and symbol a token was created with. Definitional.
pure func tokName(t *grc20.Token) string

pure func tokSymbol(t *grc20.Token) string

// ASSUMED, not checked here: what NewToken returns when it returns.
assume func grc20.NewToken(name string, symbol string, decimals int, id seqid.ID, rlm realm) (*grc20.Token, *grc20.PrivateLedger)
  ensures result0 != nil && tokName(result0) == name && tokSymbol(result0) == symbol
  ensures acc(result0.id, wildcard) && acc(result0.name, wildcard) && acc(result0.symbol, wildcard)
  ensures acc(result0.decimals, wildcard) && acc(result0.ledger, wildcard) && acc(result0.origRealm, wildcard)
