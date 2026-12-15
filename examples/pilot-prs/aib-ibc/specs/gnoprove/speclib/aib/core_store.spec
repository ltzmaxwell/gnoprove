// Sibling-file contracts for read-only coreStore retirement & client lookup
// queries in gno.land/r/aib/ibc/core/store.gno (lines 158-179, 249-255).
// All four methods perform B+ tree lookups only and mutate no state.

assume pure func (cs *coreStore) isRetired(clientID string) bool
  requires cs != nil && acc(cs.retired, wildcard) && cs.retired != nil && acc(BSetTree(cs.retired), wildcard)
  ensures  result == inBSet(cs.retired, clientID)

assume pure func (cs *coreStore) isRetiredFor(clientID string, port string) bool
  requires cs != nil && acc(cs.retired, wildcard) && cs.retired != nil && acc(BSetTree(cs.retired), wildcard)
  ensures  result == (inBSet(cs.retired, clientID) || inBSet(cs.retired, clientID + "|" + port))

assume pure func (cs *coreStore) isRetiredAny(clientID string) bool
  requires cs != nil && acc(cs.retired, wildcard) && cs.retired != nil && acc(BSetTree(cs.retired), wildcard)
  ensures  inBSet(cs.retired, clientID) ==> result

assume pure func (cs *coreStore) getClient(id string) *client
  requires cs != nil && acc(cs.clientByID, wildcard)
