// Read-only RenderHome contract for p/nt/grc20/v0 Token.

assume pure func (t grc20.Token) RenderHome() string
  requires acc(Ledger(t.ledger), wildcard)
  ensures  len(result) >= 0
