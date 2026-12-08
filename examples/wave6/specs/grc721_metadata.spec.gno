package metadata

// @ use "avl/map" storage
// @ use "grc721/core"
// @ use "std/chain"

// @ ensures result != nil && result2 != nil
// @ ensures acc(result.core, 1/2) && acc(result.st, 1/2) && acc(result2.core, 1/2) && acc(result2.st, 1/2)
// @ ensures result.st == result2.st && result.st != nil
func NewMetadata(coreLedger *grc721.PrivateLedger) (*Metadata, *Ledger)

// @ ensures result == Kind
func (m *Metadata) ExtensionKind() string

// @ requires m != nil && reads(m.core, 1/4) && m.core != nil
// @ ensures  reads(m.core, 1/4) && len(result) >= 0
func (m *Metadata) TokenID() string

// @ requires m != nil && reads(m.st, 1/2) && m.st != nil && reads(m.st.uris, 1/2) && reads(MapTree(m.st.uris), 1/2)
// @ requires forall k string :: { stored(m.st.uris, k) } stored(m.st.uris, k) != nil ==> len(stored(m.st.uris, k).(string)) >= 0
// @ ensures  reads(m.st, 1/2) && reads(m.st.uris, 1/2) && reads(MapTree(m.st.uris), 1/2)
func (m *Metadata) TokenURI(tid grc721.TokenID) (string, error)

// @ requires m != nil && reads(m.st, 1/2) && m.st != nil && reads(m.st.data, 1/2) && reads(MapTree(m.st.data), 1/2)
// @ requires forall k string :: { stored(m.st.data, k) } stored(m.st.data, k) != nil ==> len(stored(m.st.data, k).(Data).Name) >= 0
// @ ensures  reads(m.st, 1/2) && reads(m.st.data, 1/2) && reads(MapTree(m.st.data), 1/2)
func (m *Metadata) TokenMetadata(tid grc721.TokenID) (Data, error)

// @ requires m != nil && reads(m.st, 1/4) && m.st != nil && reads(m.st.uris, 1/4) && reads(MapTree(m.st.uris), 1/4)
// @ ensures  reads(m.st, 1/4) && reads(m.st.uris, 1/4) && reads(MapTree(m.st.uris), 1/4)
func (m *Metadata) HasTokenURI(tid grc721.TokenID) bool

// @ requires m != nil && reads(m.st, 1/4) && m.st != nil && reads(m.st.data, 1/4) && reads(MapTree(m.st.data), 1/4)
// @ ensures  reads(m.st, 1/4) && reads(m.st.data, 1/4) && reads(MapTree(m.st.data), 1/4)
func (m *Metadata) HasMetadata(tid grc721.TokenID) bool

// @ requires led != nil && reads(led.core, 1/4) && led.core != nil && reads(led.st, 1/4) && led.st != nil && reads(led.st.uris, 1/4) && owns(MapTree(led.st.uris))
// @ ensures  reads(led.core, 1/4) && reads(led.st, 1/4) && reads(led.st.uris, 1/4) && owns(MapTree(led.st.uris))
func (led *Ledger) SetTokenURI(tid grc721.TokenID, uri string) error

// @ requires led != nil && reads(led.core, 1/4) && led.core != nil && reads(led.st, 1/4) && led.st != nil && reads(led.st.data, 1/4) && owns(MapTree(led.st.data))
// @ ensures  reads(led.core, 1/4) && reads(led.st, 1/4) && reads(led.st.data, 1/4) && owns(MapTree(led.st.data))
func (led *Ledger) SetTokenMetadata(tid grc721.TokenID, data Data) error

// @ ensures result == Kind
func (led *Ledger) ExtensionKind() string

// @ requires led != nil && reads(led.st, 1/4) && led.st != nil && reads(led.st.uris, 1/4) && owns(MapTree(led.st.uris)) && reads(led.st.data, 1/4) && owns(MapTree(led.st.data))
// @ ensures  reads(led.st, 1/4) && reads(led.st.uris, 1/4) && owns(MapTree(led.st.uris)) && reads(led.st.data, 1/4) && owns(MapTree(led.st.data))
// @ ensures  stored(led.st.uris, tid.String()) == nil && stored(led.st.data, tid.String()) == nil
func (led *Ledger) OnBurn(tid grc721.TokenID)
