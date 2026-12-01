package metadata

// @ use "avl/map" storage
// @ use "std/address"
// @ use "std/realm"

import (
	"chain"

	"gno.land/p/nt/grc721/v0"
)

const Kind = "metadata"

// NewMetadata attaches a metadata extension and registers it as a core Extension.
// Attach it before the first mint so every token is indexed.
// @ requires coreLedger != nil
// @ ensures  result != nil && result2 != nil
// @ ensures  result.st == result2.st && result.core == result2.core
func NewMetadata(coreLedger *grc721.PrivateLedger) (*Metadata, *Ledger) {
	if coreLedger == nil {
		panic("metadata: nil core ledger")
	}

	st := &storage{}
	core := coreLedger.ReadToken()
	led := &Ledger{core: core, st: st}
	coreLedger.RegisterExtension(led)

	return &Metadata{core: core, st: st}, led
}

// @ ensures result == Kind
func (m *Metadata) ExtensionKind() string { return Kind }

// @ requires reads(m.core)
// @ ensures  reads(m.core) && result == m.core.ID()
func (m *Metadata) TokenID() string { return m.core.ID() }

// @ requires reads(m.st) && reads(m.st.uris)
// @ ensures  reads(m.st) && reads(m.st.uris)
// @ ensures  stored(m.st.uris, tid.String()) == nil ==> result == "" && result2 != nil
// @ ensures  result2 == nil ==> stored(m.st.uris, tid.String()) == any(result)
func (m *Metadata) TokenURI(tid grc721.TokenID) (string, error) {
	v := m.st.uris.Get(tid.String())
	if v == nil {
		return "", ErrNoTokenURI
	}

	return v.(string), nil
}

// @ requires reads(m.st) && reads(m.st.data)
// @ ensures  reads(m.st) && reads(m.st.data)
// @ ensures  stored(m.st.data, tid.String()) == nil ==> result2 != nil
// @ ensures  result2 == nil ==> stored(m.st.data, tid.String()) == any(result)
func (m *Metadata) TokenMetadata(tid grc721.TokenID) (Data, error) {
	v := m.st.data.Get(tid.String())
	if v == nil {
		return Data{}, ErrNoMetadata
	}

	return v.(Data), nil
}

// @ requires reads(m.st) && reads(m.st.uris)
// @ ensures  reads(m.st) && reads(m.st.uris)
// @ ensures  result == m.st.uris.Has(tid.String())
func (m *Metadata) HasTokenURI(tid grc721.TokenID) bool {
	return m.st.uris.Has(tid.String())
}

// @ requires reads(m.st) && reads(m.st.data)
// @ ensures  reads(m.st) && reads(m.st.data)
// @ ensures  result == m.st.data.Has(tid.String())
func (m *Metadata) HasMetadata(tid grc721.TokenID) bool {
	return m.st.data.Has(tid.String())
}

// SetTokenURI sets the EIP-721 tokenURI of tid; issuer-only so a holder cannot
// rewrite the URI after acquisition.
// @ requires owns(led.st.uris)
// @ ensures  owns(led.st.uris)
// @ ensures  result == nil ==> stored(led.st.uris, tid.String()) == any(uri)
// @ ensures  result != nil ==> unchanged(led.st.uris)
func (led *Ledger) SetTokenURI(tid grc721.TokenID, uri string) error {
	if _, err := led.core.OwnerOf(tid); err != nil {
		return ErrTokenNotMinted
	}

	led.st.uris.Set(tid.String(), uri)

	chain.Emit(
		TokenURIUpdateEvent,
		"token", led.core.ID(),
		"tokenId", tid.String(),
		"uri", uri,
	)

	return nil
}

// SetTokenMetadata sets the OpenSea on-chain metadata of tid; issuer-only.
// @ requires owns(led.st.data)
// @ ensures  owns(led.st.data)
// @ ensures  result == nil ==> stored(led.st.data, tid.String()) == any(data)
// @ ensures  result != nil ==> unchanged(led.st.data)
func (led *Ledger) SetTokenMetadata(tid grc721.TokenID, data Data) error {
	if _, err := led.core.OwnerOf(tid); err != nil {
		return ErrTokenNotMinted
	}

	led.st.data.Set(tid.String(), data)

	chain.Emit(
		MetadataUpdateEvent,
		"token", led.core.ID(),
		"tokenId", tid.String(),
	)

	return nil
}

// @ ensures result == Kind
func (led *Ledger) ExtensionKind() string { return Kind }

// @ ensures unchanged(led.st.uris) && unchanged(led.st.data)
func (led *Ledger) OnMint(to address, tid grc721.TokenID)           {}
// @ ensures unchanged(led.st.uris) && unchanged(led.st.data)
func (led *Ledger) OnTransfer(from, to address, tid grc721.TokenID) {}

// OnBurn clears per-token state so it cannot resurface on re-mint.
// @ requires owns(led.st.uris) && owns(led.st.data)
// @ ensures  owns(led.st.uris) && owns(led.st.data)
// @ ensures  stored(led.st.uris, tid.String()) == nil && stored(led.st.data, tid.String()) == nil
func (led *Ledger) OnBurn(tid grc721.TokenID) {
	tidStr := tid.String()
	led.st.uris.Remove(tidStr)
	led.st.data.Remove(tidStr)
}
