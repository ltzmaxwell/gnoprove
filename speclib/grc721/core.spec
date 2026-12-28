// Contracts for gno.land/p/nt/grc721/v0 core Token and PrivateLedger methods
// used by GRC721 extensions (metadata, royalty, enumerable).
// ReadToken is nil on a ledger NewToken did not make.
// Every clause is restated in oracle/grc721_core and run on the real GnoVM.

assume func (led *grc721.PrivateLedger) ReadToken() *grc721.Token
  requires led != nil
  ensures  true

assume func (led *grc721.PrivateLedger) RegisterExtension(ext grc721.Extension)
  requires led != nil && ext != nil
  ensures  true

assume pure func (tok *grc721.Token) ID() string
  requires tok != nil
  ensures  len(result) >= 0

assume func (tok *grc721.Token) OwnerOf(tid grc721.TokenID) (address, error)
  requires tok != nil
  ensures  true

assume pure func (t grc721.TokenID) String() string
  ensures len(result) >= 0
