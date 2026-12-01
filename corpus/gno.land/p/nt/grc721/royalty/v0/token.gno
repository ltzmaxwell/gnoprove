package royalty

// @ use "avl/map" storage
// @ use "std/address"
// @ use "std/realm"

import (
	"chain"
	"math"
	"strconv"

	"gno.land/p/nt/grc721/v0"
)

const Kind = "royalty"

// NewRoyalty attaches a royalty extension; maxBps caps every rate and must be 0..10000.
// @ requires coreLedger != nil && maxBps >= 0 && maxBps <= FeeDenominator
// @ ensures  result != nil && result2 != nil
// @ ensures  result.st == result2.st && result.st.maxBps == maxBps
func NewRoyalty(coreLedger *grc721.PrivateLedger, maxBps int64) (*Royalty, *Ledger) {
	if coreLedger == nil {
		panic("royalty: nil core ledger")
	}

	if maxBps < 0 || maxBps > FeeDenominator {
		panic(ErrMaxBpsRange)
	}

	st := &storage{maxBps: maxBps}
	core := coreLedger.ReadToken()
	led := &Ledger{core: core, st: st}

	coreLedger.RegisterExtension(led)

	return &Royalty{core: core, st: st}, led
}

// @ ensures result == Kind
func (r *Royalty) ExtensionKind() string { return Kind }

// @ requires reads(r.core)
// @ ensures  reads(r.core) && result == r.core.ID()
func (r *Royalty) TokenID() string { return r.core.ID() }

// @ requires reads(r.st.maxBps)
// @ ensures  reads(r.st.maxBps) && result == r.st.maxBps
func (r *Royalty) MaxBps() int64 { return r.st.maxBps }

// RoyaltyInfo implements EIP-2981; per-token override takes precedence over the
// default, and no royalty returns (zeroAddress, 0) — the "no royalty" signal.
// @ requires reads(r.st) && reads(r.st.perToken) && reads(r.st.hasDefault) && reads(r.st.def)
// @ ensures  reads(r.st) && reads(r.st.perToken) && reads(r.st.hasDefault) && reads(r.st.def)
// @ ensures  salePrice < 0 ==> result == "" && result2 == 0 && result3 != nil
// @ ensures  result3 != nil ==> result == "" && result2 == 0
// @ ensures  result3 == nil ==> result2 >= 0 && result2 <= salePrice
func (r *Royalty) RoyaltyInfo(tid grc721.TokenID, salePrice int64) (address, int64, error) {
	if salePrice < 0 {
		return zeroAddress, 0, ErrInvalidSalePrice
	}

	info, ok := r.resolve(tid)
	if !ok {
		return zeroAddress, 0, nil
	}

	if info.Bps != 0 && salePrice > math.MaxInt64/info.Bps {
		return zeroAddress, 0, ErrInvalidSalePrice
	}

	amount := salePrice * info.Bps / FeeDenominator

	return info.Receiver, amount, nil
}

// @ requires reads(r.st.hasDefault) && reads(r.st.def)
// @ ensures  reads(r.st.hasDefault) && reads(r.st.def)
// @ ensures  !r.st.hasDefault ==> result2 == false && result.Receiver == ""
// @ ensures  r.st.hasDefault ==> result2 == true && result == r.st.def
func (r *Royalty) DefaultRoyalty() (RoyaltyInfo, bool) {
	if !r.st.hasDefault {
		return RoyaltyInfo{}, false
	}

	return r.st.def, true
}

// @ requires reads(r.st) && reads(r.st.perToken)
// @ ensures  reads(r.st) && reads(r.st.perToken)
// @ ensures  stored(r.st.perToken, tid.String()) == nil ==> result2 == false
// @ ensures  result2 == true ==> stored(r.st.perToken, tid.String()) == any(result)
func (r *Royalty) TokenRoyalty(tid grc721.TokenID) (RoyaltyInfo, bool) {
	v := r.st.perToken.Get(tid.String())
	if v == nil {
		return RoyaltyInfo{}, false
	}

	return v.(RoyaltyInfo), true
}

// resolve returns the effective royalty: per-token override first, then default.
// @ requires reads(r.st) && reads(r.st.perToken) && reads(r.st.hasDefault) && reads(r.st.def)
// @ ensures  reads(r.st) && reads(r.st.perToken) && reads(r.st.hasDefault) && reads(r.st.def)
// @ ensures  stored(r.st.perToken, tid.String()) == nil && !r.st.hasDefault ==> result2 == false
// @ ensures  result2 == true ==> stored(r.st.perToken, tid.String()) == any(result) || result == r.st.def
func (r *Royalty) resolve(tid grc721.TokenID) (RoyaltyInfo, bool) {
	if v := r.st.perToken.Get(tid.String()); v != nil {
		return v.(RoyaltyInfo), true
	}

	if r.st.hasDefault {
		return r.st.def, true
	}

	return RoyaltyInfo{}, false
}

// SetDefaultRoyalty sets the collection default for tokens without an override; issuer-only.
// @ requires reads(led.st.maxBps) && owns(led.st.def) && owns(led.st.hasDefault)
// @ ensures  reads(led.st.maxBps) && owns(led.st.def) && owns(led.st.hasDefault)
// @ ensures  result == nil ==> led.st.hasDefault && led.st.def.Receiver == receiver && led.st.def.Bps == bps
// @ ensures  result != nil ==> unchanged(led.st.def) && unchanged(led.st.hasDefault)
func (led *Ledger) SetDefaultRoyalty(receiver address, bps int64) error {
	if err := led.validate(receiver, bps); err != nil {
		return err
	}

	led.st.def = RoyaltyInfo{Receiver: receiver, Bps: bps}
	led.st.hasDefault = true

	led.emitRoyaltyUpdate("default", "", receiver, bps)
	return nil
}

// @ requires owns(led.st.def) && owns(led.st.hasDefault)
// @ ensures  owns(led.st.def) && owns(led.st.hasDefault)
// @ ensures  !led.st.hasDefault && led.st.def.Bps == 0 && led.st.def.Receiver == ""
func (led *Ledger) DeleteDefaultRoyalty() {
	led.st.hasDefault = false
	led.st.def = RoyaltyInfo{}

	led.emitRoyaltyUpdate("default", "", zeroAddress, 0)
}

// SetTokenRoyalty sets a per-token override for tid; issuer-only.
// @ requires reads(led.st.maxBps) && owns(led.st.perToken)
// @ ensures  reads(led.st.maxBps) && owns(led.st.perToken)
// @ ensures  result == nil ==> stored(led.st.perToken, tid.String()) != nil
// @ ensures  result != nil ==> unchanged(led.st.perToken)
func (led *Ledger) SetTokenRoyalty(tid grc721.TokenID, receiver address, bps int64) error {
	if _, err := led.core.OwnerOf(tid); err != nil {
		return ErrTokenNotMinted
	}

	if err := led.validate(receiver, bps); err != nil {
		return err
	}

	led.st.perToken.Set(tid.String(), RoyaltyInfo{Receiver: receiver, Bps: bps})

	led.emitRoyaltyUpdate("token", tid.String(), receiver, bps)
	return nil
}

// DeleteTokenRoyalty clears the per-token override, falling back to the default.
// @ requires owns(led.st.perToken)
// @ ensures  owns(led.st.perToken)
// @ ensures  stored(led.st.perToken, tid.String()) == nil
func (led *Ledger) DeleteTokenRoyalty(tid grc721.TokenID) {
	led.st.perToken.Remove(tid.String())

	led.emitRoyaltyUpdate("token", tid.String(), zeroAddress, 0)
}

// emitRoyaltyUpdate signals a royalty change (EIP-2981 defines no events); a
// cleared royalty is reported as an empty receiver and bps 0.
// @ requires reads(led.core)
// @ ensures  reads(led.core)
func (led *Ledger) emitRoyaltyUpdate(scope, tokenID string, receiver address, bps int64) {
	chain.Emit(
		RoyaltyUpdateEvent,
		"token", led.core.ID(),
		"scope", scope,
		"tokenId", tokenID,
		"receiver", receiver.String(),
		"bps", strconv.FormatInt(bps, 10),
	)
}

// @ requires reads(led.st.maxBps)
// @ ensures  reads(led.st.maxBps)
// @ ensures  (result == nil) == (receiver.IsValid() && bps >= 0 && bps <= led.st.maxBps)
func (led *Ledger) validate(receiver address, bps int64) error {
	if !receiver.IsValid() {
		return ErrInvalidReceiver
	}

	if bps < 0 || bps > led.st.maxBps {
		return ErrInvalidBps
	}

	return nil
}

// @ ensures result == Kind
func (led *Ledger) ExtensionKind() string { return Kind }

// @ ensures unchanged(led.st.perToken)
func (led *Ledger) OnMint(to address, tid grc721.TokenID)           {}
// @ ensures unchanged(led.st.perToken)
func (led *Ledger) OnTransfer(from, to address, tid grc721.TokenID) {}

// OnBurn clears the per-token override (cannot resurface on re-mint) but keeps
// the default, which is collection-level policy, not per-token state.
// @ requires owns(led.st.perToken) && reads(led.st.hasDefault) && reads(led.st.def)
// @ ensures  owns(led.st.perToken) && reads(led.st.hasDefault) && reads(led.st.def)
// @ ensures  stored(led.st.perToken, tid.String()) == nil && unchanged(led.st.hasDefault) && unchanged(led.st.def)
func (led *Ledger) OnBurn(tid grc721.TokenID) {
	led.st.perToken.Remove(tid.String())
}
