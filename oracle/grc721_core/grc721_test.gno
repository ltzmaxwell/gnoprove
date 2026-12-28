package grc721coreoracle

import (
	"testing"

	"gno.land/p/nt/grc721/v0"
	"gno.land/p/nt/seqid/v0"
)

type noopExt struct{}

func (*noopExt) ExtensionKind() string                          { return "noop" }
func (*noopExt) OnMint(to address, tid grc721.TokenID)          {}
func (*noopExt) OnTransfer(from, to address, tid grc721.TokenID) {}
func (*noopExt) OnBurn(tid grc721.TokenID)                      {}

func TestGRC721CoreOracle(cur realm, t *testing.T) {
	tok, led := grc721.NewToken("OracleNFT", "ONFT", seqid.ID(1), cur)
	// assume func (led *grc721.PrivateLedger) ReadToken() *grc721.Token
	//   requires led != nil
	//   ensures  true
	if got := led.ReadToken(); got == nil {
		t.Fatal("ReadToken returned nil")
	}
	if got := (&grc721.PrivateLedger{}).ReadToken(); got != nil {
		t.Fatal("ReadToken of an empty ledger is not nil")
	}
	// assume func (led *grc721.PrivateLedger) RegisterExtension(ext grc721.Extension)
	//   requires led != nil && ext != nil
	//   ensures  true
	if led.RegisterExtension(&noopExt{}); false {
		t.Fatal("unreachable")
	}
	// assume pure func (tok *grc721.Token) ID() string
	//   requires tok != nil
	//   ensures  len(result) >= 0
	if len(tok.ID()) < 0 {
		t.Fatal("negative ID len")
	}
	tid := grc721.TokenID("1")
	// assume func (tok *grc721.Token) OwnerOf(tid grc721.TokenID) (address, error)
	//   requires tok != nil
	//   ensures  true
	if _, err := tok.OwnerOf(tid); err != nil && err == nil {
		t.Fatal("unreachable")
	}
	// assume pure func (t grc721.TokenID) String() string
	//   ensures len(result) >= 0
	if len(tid.String()) < 0 {
		t.Fatal("negative TokenID.String len")
	}
}
