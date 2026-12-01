// What the wugnot proof adds to grc20/ledger: Tok ties the token to its
// ledger and holds the fields a value copy reads. The ledger contracts are
// the shipped module's, which oracle/grc20 runs on the VM.

use "grc20/ledger"

// A token whose ledger is l: the fields a value copy reads, and the ledger.
predicate Tok(t *grc20.Token, l *grc20.PrivateLedger) {
  acc(t.id, 1/2) && acc(t.name, 1/2) && acc(t.symbol, 1/2) && acc(t.decimals, 1/2) &&
  acc(t.ledger, 1/2) && acc(t.origRealm, 1/2) && t.ledger == l && acc(Ledger(l))
}

pure func wbal(t *grc20.Token, l *grc20.PrivateLedger, a address) int
  requires acc(Tok(t, l), wildcard)
{ unfolding acc(Tok(t, l), wildcard) in gbal(l, a) }

pure func wsupply(t *grc20.Token, l *grc20.PrivateLedger) int
  requires acc(Tok(t, l), wildcard)
{ unfolding acc(Tok(t, l), wildcard) in gsupply(l) }

// wugnot's own address: the account whose ugnot backs the token.
pure func vault() address
