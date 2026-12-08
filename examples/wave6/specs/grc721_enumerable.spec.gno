package enumerable

// @ use "avl/map" storage
// @ use "grc721/core"

// @ ensures result != nil && result2 != nil
// @ ensures acc(result.core, 1/2) && acc(result.st, 1/2) && acc(result2.core, 1/2) && acc(result2.st, 1/2)
// @ ensures result.st == result2.st && result.st != nil
func NewEnumerable(coreLedger *grc721.PrivateLedger) (*Enumerable, *Ledger)

// @ ensures result == Kind
func (e *Enumerable) ExtensionKind() string

// @ requires e != nil && reads(e.core, 1/4) && e.core != nil
// @ ensures  reads(e.core, 1/4) && len(result) >= 0
func (e *Enumerable) TokenID() string

// @ requires e != nil && reads(e.st, 1/4) && e.st != nil && reads(e.st.allTokens, 1/4)
// @ ensures  reads(e.st, 1/4) && reads(e.st.allTokens, 1/4) && result == len(e.st.allTokens)
func (e *Enumerable) TotalSupply() int64

// @ requires e != nil && reads(e.st, 1/4) && e.st != nil && readsAll(e.st.allTokens, 1/4)
// @ ensures  reads(e.st, 1/4) && readsAll(e.st.allTokens, 1/4)
// @ ensures  (index < 0 || index >= len(e.st.allTokens)) ==> result2 != nil
// @ ensures  (0 <= index && index < len(e.st.allTokens)) ==> result2 == nil
func (e *Enumerable) TokenByIndex(index int64) (grc721.TokenID, error)

// @ requires e != nil && reads(e.st, 3/4) && e.st != nil && reads(e.st.owned, 3/4) && reads(MapTree(e.st.owned), 3/4)
// @ requires stored(e.st.owned, owner.String()) != nil ==> stored(e.st.owned, owner.String()).(*tokenList) != nil && readsAll(stored(e.st.owned, owner.String()).(*tokenList).ids, 1/2)
// @ ensures  reads(e.st, 3/4) && reads(e.st.owned, 3/4) && reads(MapTree(e.st.owned), 3/4)
func (e *Enumerable) TokenOfOwnerByIndex(owner address, index int64) (grc721.TokenID, error)

// @ requires e != nil && reads(e.st, 1/2) && e.st != nil && reads(e.st.owned, 1/2) && reads(MapTree(e.st.owned), 1/2)
// @ requires stored(e.st.owned, owner.String()) != nil ==> stored(e.st.owned, owner.String()).(*tokenList) != nil
// @ ensures  reads(e.st, 1/2) && reads(e.st.owned, 1/2) && reads(MapTree(e.st.owned), 1/2)
// @ ensures  stored(e.st.owned, owner.String()) != nil ==> result == stored(e.st.owned, owner.String()).(*tokenList)
// @ ensures  stored(e.st.owned, owner.String()) == nil ==> result == nil
func (e *Enumerable) ownedList(owner address) *tokenList

// @ ensures result == Kind
func (led *Ledger) ExtensionKind() string

// @ requires led != nil && reads(led.st, 1/2) && led.st != nil
// @ requires ownsAll(led.st.allTokens) && reads(led.st.allIndex, 1/2) && owns(MapTree(led.st.allIndex))
// @ requires reads(led.st.owned, 1/2) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/2) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/2) && owns(MapTree(led.st.owner))
// @ requires stored(led.st.owned, to.String()) != nil ==> stored(led.st.owned, to.String()).(*tokenList) != nil && ownsAll(stored(led.st.owned, to.String()).(*tokenList).ids)
// @ ensures  reads(led.st, 1/2) && ownsAll(led.st.allTokens) && reads(led.st.allIndex, 1/2) && owns(MapTree(led.st.allIndex))
// @ ensures  reads(led.st.owned, 1/2) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/2) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/2) && owns(MapTree(led.st.owner))
func (led *Ledger) OnMint(to address, tid grc721.TokenID)

// @ requires led != nil && reads(led.st, 1/2) && led.st != nil
// @ requires reads(led.st.owned, 1/2) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/2) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/2) && owns(MapTree(led.st.owner))
// @ requires from != to && stored(led.st.owned, from.String()) != nil && stored(led.st.owned, to.String()) != nil ==> stored(led.st.owned, from.String()).(*tokenList) != stored(led.st.owned, to.String()).(*tokenList)
// @ requires stored(led.st.owned, from.String()) != nil ==> stored(led.st.owned, from.String()).(*tokenList) != nil && ownsAll(stored(led.st.owned, from.String()).(*tokenList).ids)
// @ requires from != to && stored(led.st.owned, to.String()) != nil ==> stored(led.st.owned, to.String()).(*tokenList) != nil && ownsAll(stored(led.st.owned, to.String()).(*tokenList).ids)
// @ requires stored(led.st.owned, from.String()) != nil && stored(led.st.ownedIndex, tid.String()) != nil ==> 0 <= stored(led.st.ownedIndex, tid.String()).(int) && stored(led.st.ownedIndex, tid.String()).(int) < len(stored(led.st.owned, from.String()).(*tokenList).ids)
// @ ensures  reads(led.st, 1/2) && reads(led.st.owned, 1/2) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/2) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/2) && owns(MapTree(led.st.owner))
func (led *Ledger) OnTransfer(from, to address, tid grc721.TokenID)

// @ requires led != nil && reads(led.st, 1/2) && led.st != nil
// @ requires ownsAll(led.st.allTokens) && reads(led.st.allIndex, 1/2) && owns(MapTree(led.st.allIndex))
// @ requires reads(led.st.owned, 1/2) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/2) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/2) && owns(MapTree(led.st.owner))
// @ requires stored(led.st.allIndex, tid.String()) != nil ==> 0 <= stored(led.st.allIndex, tid.String()).(int) && stored(led.st.allIndex, tid.String()).(int) < len(led.st.allTokens)
// @ requires stored(led.st.owner, tid.String()) != nil ==> (stored(led.st.owned, stored(led.st.owner, tid.String()).(address).String()) != nil ==> stored(led.st.owned, stored(led.st.owner, tid.String()).(address).String()).(*tokenList) != nil && ownsAll(stored(led.st.owned, stored(led.st.owner, tid.String()).(address).String()).(*tokenList).ids))
// @ requires stored(led.st.owner, tid.String()) != nil ==> (stored(led.st.owned, stored(led.st.owner, tid.String()).(address).String()) != nil && stored(led.st.ownedIndex, tid.String()) != nil ==> 0 <= stored(led.st.ownedIndex, tid.String()).(int) && stored(led.st.ownedIndex, tid.String()).(int) < len(stored(led.st.owned, stored(led.st.owner, tid.String()).(address).String()).(*tokenList).ids))
// @ ensures  reads(led.st, 1/2) && ownsAll(led.st.allTokens) && reads(led.st.allIndex, 1/2) && owns(MapTree(led.st.allIndex))
// @ ensures  reads(led.st.owned, 1/2) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/2) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/2) && owns(MapTree(led.st.owner))
func (led *Ledger) OnBurn(tid grc721.TokenID)

// @ requires led != nil && reads(led.st, 1/4) && led.st != nil && ownsAll(led.st.allTokens) && reads(led.st.allIndex, 1/4) && owns(MapTree(led.st.allIndex))
// @ ensures  reads(led.st, 1/4) && ownsAll(led.st.allTokens) && reads(led.st.allIndex, 1/4) && owns(MapTree(led.st.allIndex)) && len(led.st.allTokens) == old(len(led.st.allTokens)) + 1
func (led *Ledger) addToAll(tid grc721.TokenID)

// @ requires led != nil && reads(led.st, 1/4) && led.st != nil && ownsAll(led.st.allTokens) && reads(led.st.allIndex, 1/4) && owns(MapTree(led.st.allIndex))
// @ requires stored(led.st.allIndex, tid.String()) != nil ==> 0 <= stored(led.st.allIndex, tid.String()).(int) && stored(led.st.allIndex, tid.String()).(int) < len(led.st.allTokens)
// @ ensures  reads(led.st, 1/4) && ownsAll(led.st.allTokens) && reads(led.st.allIndex, 1/4) && owns(MapTree(led.st.allIndex))
func (led *Ledger) removeFromAll(tid grc721.TokenID)

// @ requires led != nil && reads(led.st, 1/4) && led.st != nil
// @ requires reads(led.st.owned, 1/4) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/4) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/4) && owns(MapTree(led.st.owner))
// @ requires stored(led.st.owned, owner.String()) != nil ==> stored(led.st.owned, owner.String()).(*tokenList) != nil && ownsAll(stored(led.st.owned, owner.String()).(*tokenList).ids)
// @ ensures  reads(led.st, 1/4) && reads(led.st.owned, 1/4) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/4) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/4) && owns(MapTree(led.st.owner))
// @ ensures  stored(led.st.owned, owner.String()) != nil && stored(led.st.owned, owner.String()).(*tokenList) != nil && ownsAll(stored(led.st.owned, owner.String()).(*tokenList).ids)
func (led *Ledger) addToOwner(owner address, tid grc721.TokenID)

// @ requires led != nil && reads(led.st, 1/4) && led.st != nil
// @ requires reads(led.st.owned, 1/4) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/4) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/4) && owns(MapTree(led.st.owner))
// @ requires stored(led.st.owned, owner.String()) != nil ==> stored(led.st.owned, owner.String()).(*tokenList) != nil && ownsAll(stored(led.st.owned, owner.String()).(*tokenList).ids)
// @ requires stored(led.st.owned, owner.String()) != nil && stored(led.st.ownedIndex, tid.String()) != nil ==> 0 <= stored(led.st.ownedIndex, tid.String()).(int) && stored(led.st.ownedIndex, tid.String()).(int) < len(stored(led.st.owned, owner.String()).(*tokenList).ids)
// @ ensures  reads(led.st, 1/4) && reads(led.st.owned, 1/4) && owns(MapTree(led.st.owned)) && reads(led.st.ownedIndex, 1/4) && owns(MapTree(led.st.ownedIndex)) && reads(led.st.owner, 1/4) && owns(MapTree(led.st.owner))
// @ ensures  forall k string :: { stored(led.st.owned, k) } k != owner.String() ==> stored(led.st.owned, k) == old(stored(led.st.owned, k))
// @ ensures  stored(led.st.owned, owner.String()) != nil ==> stored(led.st.owned, owner.String()).(*tokenList) != nil && ownsAll(stored(led.st.owned, owner.String()).(*tokenList).ids)
func (led *Ledger) removeFromOwner(owner address, tid grc721.TokenID)
