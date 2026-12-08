package royalty

// @ use "avl/map" storage
// @ use "grc721/core"
// @ use "std/chain"

// @ ensures result != nil && result2 != nil
// @ ensures acc(result.core, 1/2) && acc(result.st, 1/2) && acc(result2.core, 1/2) && acc(result2.st, 1/2)
// @ ensures result.st == result2.st && result.st != nil
// @ ensures 0 <= maxBps && maxBps <= FeeDenominator
func NewRoyalty(coreLedger *grc721.PrivateLedger, maxBps int64) (*Royalty, *Ledger)

// @ ensures result == Kind
func (r *Royalty) ExtensionKind() string

// @ requires r != nil && reads(r.core, 1/4) && r.core != nil
// @ ensures  reads(r.core, 1/4) && len(result) >= 0
func (r *Royalty) TokenID() string

// @ requires r != nil && reads(r.st, 1/4) && r.st != nil && reads(r.st.maxBps, 1/4)
// @ ensures  reads(r.st, 1/4) && reads(r.st.maxBps, 1/4) && result == r.st.maxBps
func (r *Royalty) MaxBps() int64

// @ requires r != nil && reads(r.st, 1/2) && r.st != nil && reads(r.st.hasDefault, 1/2) && reads(r.st.def, 1/2) && reads(r.st.perToken, 1/2) && reads(MapTree(r.st.perToken), 1/2)
// @ requires r.st.hasDefault ==> 0 <= r.st.def.Bps && r.st.def.Bps <= FeeDenominator
// @ requires forall k string :: { stored(r.st.perToken, k) } stored(r.st.perToken, k) != nil ==> 0 <= stored(r.st.perToken, k).(RoyaltyInfo).Bps && stored(r.st.perToken, k).(RoyaltyInfo).Bps <= FeeDenominator
// @ ensures  reads(r.st, 1/2) && reads(r.st.hasDefault, 1/2) && reads(r.st.def, 1/2) && reads(r.st.perToken, 1/2) && reads(MapTree(r.st.perToken), 1/2)
// @ ensures  result3 == nil ==> 0 <= result2 && result2 <= salePrice
func (r *Royalty) RoyaltyInfo(tid grc721.TokenID, salePrice int64) (address, int64, error)

// @ requires r != nil && reads(r.st, 1/4) && r.st != nil && reads(r.st.hasDefault, 1/4) && reads(r.st.def, 1/4)
// @ ensures  reads(r.st, 1/4) && reads(r.st.hasDefault, 1/4) && reads(r.st.def, 1/4) && result2 == r.st.hasDefault
func (r *Royalty) DefaultRoyalty() (RoyaltyInfo, bool)

// @ requires r != nil && reads(r.st, 1/2) && r.st != nil && reads(r.st.perToken, 1/2) && reads(MapTree(r.st.perToken), 1/2)
// @ requires forall k string :: { stored(r.st.perToken, k) } stored(r.st.perToken, k) != nil ==> stored(r.st.perToken, k).(RoyaltyInfo).Bps >= 0
// @ ensures  reads(r.st, 1/2) && reads(r.st.perToken, 1/2) && reads(MapTree(r.st.perToken), 1/2)
func (r *Royalty) TokenRoyalty(tid grc721.TokenID) (RoyaltyInfo, bool)

// @ requires r != nil && reads(r.st, 1/2) && r.st != nil && reads(r.st.hasDefault, 1/2) && reads(r.st.def, 1/2) && reads(r.st.perToken, 1/2) && reads(MapTree(r.st.perToken), 1/2)
// @ requires r.st.hasDefault ==> 0 <= r.st.def.Bps && r.st.def.Bps <= FeeDenominator
// @ requires forall k string :: { stored(r.st.perToken, k) } stored(r.st.perToken, k) != nil ==> 0 <= stored(r.st.perToken, k).(RoyaltyInfo).Bps && stored(r.st.perToken, k).(RoyaltyInfo).Bps <= FeeDenominator
// @ ensures  reads(r.st, 1/2) && reads(r.st.hasDefault, 1/2) && reads(r.st.def, 1/2) && reads(r.st.perToken, 1/2) && reads(MapTree(r.st.perToken), 1/2)
// @ ensures  result2 ==> 0 <= result.Bps && result.Bps <= FeeDenominator
func (r *Royalty) resolve(tid grc721.TokenID) (RoyaltyInfo, bool)

// @ requires led != nil && reads(led.core, 1/2) && led.core != nil && reads(led.st, 1/2) && led.st != nil && reads(led.st.maxBps, 1/2) && acc(led.st.def) && acc(led.st.hasDefault)
// @ ensures  reads(led.core, 1/2) && reads(led.st, 1/2) && reads(led.st.maxBps, 1/2) && acc(led.st.def) && acc(led.st.hasDefault)
// @ ensures  result == nil ==> led.st.hasDefault && led.st.def.Bps == bps && 0 <= bps && bps <= led.st.maxBps
func (led *Ledger) SetDefaultRoyalty(receiver address, bps int64) error

// @ requires led != nil && reads(led.core, 1/2) && led.core != nil && reads(led.st, 1/2) && led.st != nil && acc(led.st.def) && acc(led.st.hasDefault)
// @ ensures  reads(led.core, 1/2) && reads(led.st, 1/2) && acc(led.st.def) && acc(led.st.hasDefault) && !led.st.hasDefault
func (led *Ledger) DeleteDefaultRoyalty()

// @ requires led != nil && reads(led.core, 1/2) && led.core != nil && reads(led.st, 1/2) && led.st != nil && reads(led.st.maxBps, 1/2) && reads(led.st.perToken, 1/2) && owns(MapTree(led.st.perToken))
// @ ensures  reads(led.core, 1/2) && reads(led.st, 1/2) && reads(led.st.maxBps, 1/2) && reads(led.st.perToken, 1/2) && owns(MapTree(led.st.perToken))
// @ ensures  result == nil ==> 0 <= bps && bps <= led.st.maxBps
func (led *Ledger) SetTokenRoyalty(tid grc721.TokenID, receiver address, bps int64) error

// @ requires led != nil && reads(led.core, 1/2) && led.core != nil && reads(led.st, 1/2) && led.st != nil && reads(led.st.perToken, 1/2) && owns(MapTree(led.st.perToken))
// @ ensures  reads(led.core, 1/2) && reads(led.st, 1/2) && reads(led.st.perToken, 1/2) && owns(MapTree(led.st.perToken)) && stored(led.st.perToken, tid.String()) == nil
func (led *Ledger) DeleteTokenRoyalty(tid grc721.TokenID)

// @ requires led != nil && reads(led.core, 1/4) && led.core != nil
// @ ensures  reads(led.core, 1/4)
func (led *Ledger) emitRoyaltyUpdate(scope, tokenID string, receiver address, bps int64)

// @ requires led != nil && reads(led.st, 1/4) && led.st != nil && reads(led.st.maxBps, 1/4)
// @ ensures  reads(led.st, 1/4) && reads(led.st.maxBps, 1/4)
// @ ensures  result == nil ==> receiver.IsValid() && 0 <= bps && bps <= led.st.maxBps
func (led *Ledger) validate(receiver address, bps int64) error

// @ ensures result == Kind
func (led *Ledger) ExtensionKind() string

// @ requires led != nil && reads(led.st, 1/4) && led.st != nil && reads(led.st.perToken, 1/4) && owns(MapTree(led.st.perToken))
// @ ensures  reads(led.st, 1/4) && reads(led.st.perToken, 1/4) && owns(MapTree(led.st.perToken)) && stored(led.st.perToken, tid.String()) == nil
func (led *Ledger) OnBurn(tid grc721.TokenID)
