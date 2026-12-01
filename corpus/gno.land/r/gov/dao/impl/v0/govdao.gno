package impl

// Verbatim from gno.land/r/gov/dao/impl/v0 (govdao.gno, impl.gno, types.gno,
// filter.gno, clamp.gno, render.gno's type) but for `// @` lines. Proved: a
// proposal executes at most once: PreExecuteProposal, the gate the proxy runs
// before ExecuteProposal (proxy.gno:247-260), checks Denied/Accepted first and
// sets Accepted before answering true; nothing else sets Accepted; a failed
// execution leaves it Denied. NOT stated: that the vote passed, since the gate
// `status.YesPercent(0, rlm) >= law.Supermajority` is float arithmetic the
// ghost language cannot name. That this GovDAO is the proxy's dao is a premise
// (UpdateImpl swaps it). Left out: NewGovDAO and Render (the render tree),
// AddMember and GetInstance, StringifyVotes (a nested literal) and
// proposalStatus.String (render text).
// @ use "std/realm"
// @ invariant law != nil && owns(law.Supermajority)
import (
	"gno.land/p/nt/bptree/pager/v0"
	"gno.land/p/nt/mux/v0"
	"chain"
	"chain/runtime/unsafe"
	"errors"
	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/markdown/sanitize/v0"
	"gno.land/p/nt/ufmt/v0"
	"gno.land/r/gov/dao"
	"gno.land/r/gov/dao/memberstore/v0"
	"strings"
)

/*@
// The status the statuses tree holds for pid, or nil: what GetStatus returns.
pure func statusOf(g *GovDAO, pid dao.ProposalID) *proposalStatus
@*/
var ErrMemberNotFound = errors.New("member not found")

type GovDAO struct {
	pss    ProposalsStatuses
	render *render
}

// Setting this to a global variable forces attaching the GovDAO struct to this
// realm. TODO replace with future `attach()`.
var _govdao *GovDAO

func (g *GovDAO) PreCreateProposal(_ int, rlm realm, r dao.ProposalRequest) (address, error) {
	if !g.isValidCall(0, rlm) {
		return "", errors.New(ufmt.Sprintf("proposal creation must be done directly by a user or through the r/gov/dao proxy. caller realm: %v; caller's previous: %v",
			rlm, rlm.Previous()))
	}

	// Verify that the one creating the proposal is a member.
	caller := unsafe.OriginCaller()
	mem, _ := getMembers(cross(rlm)).GetMember(caller)
	if mem == nil {
		return caller, errors.New("only members can create new proposals")
	}

	return caller, nil
}

// @ requires reads(g.pss) && reads(g.pss.BPTree)
// @ ensures  reads(g.pss) && reads(g.pss.BPTree)
func (g *GovDAO) PostCreateProposal(_ int, rlm realm, r dao.ProposalRequest, pid dao.ProposalID) {
	// Tiers Allowed to Vote
	tatv := []string{memberstore.T1, memberstore.T2, memberstore.T3}
	switch v := r.Filter().(type) {
	case FilterByTier:
		// only members from T1 are allowed to vote when adding new members to T1
		if v.Tier == memberstore.T1 {
			tatv = []string{memberstore.T1}
		}
		// only members from T1 and T2 are allowed to vote when adding new members to T2
		if v.Tier == memberstore.T2 {
			tatv = []string{memberstore.T1, memberstore.T2}
		}
	}
	g.pss.Set(pid.String(), newProposalStatus(tatv))
}

// @ requires reads(g.pss) && reads(g.pss.BPTree)
// @ requires statusOf(g, r.ProposalID) != nil && owns(statusOf(g, r.ProposalID).Accepted) && owns(statusOf(g, r.ProposalID).Denied) && reads(statusOf(g, r.ProposalID).AllVotes) && reads(statusOf(g, r.ProposalID).YesVotes) && reads(statusOf(g, r.ProposalID).NoVotes) && reads(statusOf(g, r.ProposalID).AbstainVotes) && ownsAll(statusOf(g, r.ProposalID).TiersAllowedToVote) && len(statusOf(g, r.ProposalID).TiersAllowedToVote) <= cap(statusOf(g, r.ProposalID).TiersAllowedToVote)
// @ ensures  reads(g.pss) && reads(g.pss.BPTree)
// @ ensures  statusOf(g, r.ProposalID) != nil && owns(statusOf(g, r.ProposalID).Accepted) && owns(statusOf(g, r.ProposalID).Denied) && reads(statusOf(g, r.ProposalID).AllVotes) && reads(statusOf(g, r.ProposalID).YesVotes) && reads(statusOf(g, r.ProposalID).NoVotes) && reads(statusOf(g, r.ProposalID).AbstainVotes) && ownsAll(statusOf(g, r.ProposalID).TiersAllowedToVote) && len(statusOf(g, r.ProposalID).TiersAllowedToVote) <= cap(statusOf(g, r.ProposalID).TiersAllowedToVote)
func (g *GovDAO) VoteOnProposal(_ int, rlm realm, r dao.VoteRequest) error {
	if !g.isValidCall(0, rlm) {
		return errors.New("proposal voting must be done directly by a user")
	}

	caller := unsafe.OriginCaller()
	mem, tie := getMembers(cross(rlm)).GetMember(caller)
	if mem == nil {
		return ErrMemberNotFound
	}

	status := g.pss.GetStatus(r.ProposalID)
	// @raw assume status == statusOf(g, r.dao_VoteRequest_v_ProposalID) // GetStatus reads the statuses tree, which this excerpt does not model: one status per id, set once by PostCreateProposal
	if status == nil {
		return errors.New("proposal not found")
	}

	if status.Denied || status.Accepted {
		return errors.New(ufmt.Sprintf("proposal closed. Accepted: %v", status.Accepted))
	}

	if !status.IsAllowed(tie) {
		return errors.New("member on specified tier is not allowed to vote on this proposal")
	}

	mVoted, _ := status.AllVotes.GetMember(caller)
	if mVoted != nil {
		return errors.New("already voted on proposal")
	}

	switch r.Option {
	case dao.YesVote:
		status.AllVotes.SetMember(tie, caller, mem)
		status.YesVotes.SetMember(tie, caller, mem)
	case dao.NoVote:
		status.AllVotes.SetMember(tie, caller, mem)
		status.NoVotes.SetMember(tie, caller, mem)
	case dao.AbstainVote:
		status.AllVotes.SetMember(tie, caller, mem)
		status.AbstainVotes.SetMember(tie, caller, mem)
	default:
		return errors.New("voting can only be YES, NO, or ABSTAIN")
	}

	return nil
}

// @ requires reads(g.pss) && reads(g.pss.BPTree)
// @ requires statusOf(g, pid) != nil ==> owns(statusOf(g, pid).Accepted) && owns(statusOf(g, pid).Denied) && reads(statusOf(g, pid).YesVotes) && reads(statusOf(g, pid).NoVotes) && ownsAll(statusOf(g, pid).TiersAllowedToVote) && len(statusOf(g, pid).TiersAllowedToVote) <= cap(statusOf(g, pid).TiersAllowedToVote)
// @ ensures  reads(g.pss) && reads(g.pss.BPTree)
// @ ensures  statusOf(g, pid) != nil ==> owns(statusOf(g, pid).Accepted) && owns(statusOf(g, pid).Denied) && reads(statusOf(g, pid).YesVotes) && reads(statusOf(g, pid).NoVotes) && ownsAll(statusOf(g, pid).TiersAllowedToVote) && len(statusOf(g, pid).TiersAllowedToVote) <= cap(statusOf(g, pid).TiersAllowedToVote)
// @ ensures  result ==> statusOf(g, pid) != nil && !old(statusOf(g, pid).Accepted) && !old(statusOf(g, pid).Denied) && statusOf(g, pid).Accepted
// @ ensures  statusOf(g, pid) != nil && (old(statusOf(g, pid).Accepted) || old(statusOf(g, pid).Denied)) ==> !result && unchanged(statusOf(g, pid).Accepted, statusOf(g, pid).Denied)
func (g *GovDAO) PreExecuteProposal(_ int, rlm realm, pid dao.ProposalID) (bool, error) {
	if !g.isValidCall(0, rlm) {
		return false, errors.New("proposal execution must be done directly by a user")
	}
	status := g.pss.GetStatus(pid)
	// @raw assume status == statusOf(g, pid) // GetStatus reads the statuses tree, which this excerpt does not model: one status per id, set once by PostCreateProposal
	if status == nil {
		// Unknown to this implementation: either an unknown id, or a
		// proposal created before a DAO upgrade replaced this GovDAO
		// (statuses live on the instance, so a fresh instance has none).
		// Mirrors VoteOnProposal above, which returns this same error for
		// the same lookup. Without it the nil deref panics with an opaque
		// "runtime error: nil pointer dereference" that reads like a VM
		// fault. It reports the condition only — see the ADR for why the
		// proposal still cannot be resolved.
		return false, errors.New("proposal not found")
	}
	if status.Denied || status.Accepted {
		return false, errors.New(ufmt.Sprintf("proposal already executed. Accepted: %v", status.Accepted))
	}

	if status.YesPercent(0, rlm) >= law.Supermajority {
		status.Accepted = true
		return true, nil
	}

	if status.NoPercent(0, rlm) >= law.Supermajority {
		status.Denied = true
		return false, nil
	}

	return false, errors.New(ufmt.Sprintf("proposal didn't reach supermajority yet: %v", law.Supermajority))
}

// @ requires reads(g.pss) && reads(g.pss.BPTree)
// @ requires statusOf(g, pid) != nil ==> owns(statusOf(g, pid).Accepted) && owns(statusOf(g, pid).Denied) && owns(statusOf(g, pid).DeniedReason)
// @ ensures  reads(g.pss) && reads(g.pss.BPTree)
// @ ensures  statusOf(g, pid) != nil ==> owns(statusOf(g, pid).Accepted) && owns(statusOf(g, pid).Denied) && owns(statusOf(g, pid).DeniedReason)
// @ ensures  result != nil ==> statusOf(g, pid) != nil && statusOf(g, pid).Denied && !statusOf(g, pid).Accepted
func (g *GovDAO) ExecuteProposal(_ int, rlm realm, pid dao.ProposalID, e dao.Executor) error {
	if e == nil {
		panic("an executor is required to execute the proposal")
	}

	status := g.pss.GetStatus(pid)
	// @raw assume status == statusOf(g, pid) // GetStatus reads the statuses tree, which this excerpt does not model: one status per id, set once by PostCreateProposal
	if status == nil {
		panic("proposal not found")
	}

	err := e.Execute(cross(rlm))
	if err != nil {
		status.Accepted = false
		status.Denied = true
		// Clamped on the way in, not just on the way out. The error comes from
		// the proposal's executor — third-party code — and this assignment is a
		// write to realm storage, paid for by whoever executes the proposal
		// rather than by whoever wrote the executor. Bounding it here means the
		// realm never stores a reason larger than it can display. The clamp at
		// the render site stays, because reasons stored before this change are
		// still unbounded.
		status.DeniedReason = "execution failed: " + clampField(err.Error(), maxRenderedReason)
	}
	return err
}

// isValidCall verifies that the impl method is being invoked from the
// r/gov/dao proxy via a legitimate user transaction (MsgCall or MsgRun).
//
// The proxy passes its own crossing-frame Cur as rlm when calling the
// impl methods. rlm.IsCurrent() rejects stale or stashed realm values —
// a malicious realm cannot replay a captured proxy cur to impersonate
// the proxy. After the IsCurrent() check:
//   - rlm.PkgPath() == "gno.land/r/gov/dao" identifies the proxy
//     unforgeably (pkg path is set at mint time by installCrossingCur).
//   - rlm.Previous() is the caller of the proxy.
//
// The proxy is the only legitimate entrypoint. The impl methods are
// non-crossing and take rlm as a regular argument, so a direct user
// MsgCall to them cannot supply a valid rlm: the IsCurrent() check
// rejects any forged or stashed realm value.
//
// This is also what makes the unsafe.OriginCaller()-based membership
// checks safe. Those key on the transaction origin (an EOA), which is
// correct only if the origin is the immediate caller. isValidCall
// guarantees exactly that: it admits prev only when prev.IsUser() (a
// direct EOA call or the origin's own ephemeral run realm) or when
// prev's package address equals the origin — never a third-party realm
// in the middle. Relaxing this to allow realm intermediaries would let
// one member's vote be cast under another origin: keep the two in sync.
func (g *GovDAO) isValidCall(_ int, rlm realm) bool {
	if !rlm.IsCurrent() {
		return false
	}
	if rlm.PkgPath() != "gno.land/r/gov/dao" {
		return false
	}
	prev := rlm.Previous()
	// MsgCall: proxy was called directly by an EOA (UserRealm).
	if prev.IsUser() {
		return true
	}
	// MsgRun: proxy was called from the ephemeral run realm; that
	// realm's package address equals the EOA OriginCaller.
	return chain.PackageAddress(prev.PkgPath()) == unsafe.OriginCaller()
}


var (
	law    *Law
)

func init() {
	law = &Law{
		Supermajority: 66.66, // Two thirds
	}
}

type Law struct {
	Supermajority float64
}

func NewLaw(supermajority float64) Law {
	return Law{Supermajority: supermajority}
}

// @ ensures unchanged(l.Supermajority)
func (l *Law) String() string {
	return ufmt.Sprintf("This law contains the following data:\n\n- Supermajority: %v%%", l.Supermajority)
}

// ProposalsStatuses contains the status of all the proposals indexed by the proposal ID.
type ProposalsStatuses struct {
	*bptree.BPTree // map[int]*proposalStatus
}

func NewProposalsStatuses() ProposalsStatuses {
	return ProposalsStatuses{bptree.NewBPTree32()}
}

func (pss ProposalsStatuses) GetStatus(id dao.ProposalID) *proposalStatus {
	if pss.BPTree == nil {
		return nil
	}

	pids := id.String()
	psv := pss.Get(pids)
	if psv == nil {
		return nil
	}

	ps, ok := psv.(*proposalStatus)
	if !ok {
		panic("ProposalsStatuses must contains only proposalStatus types")
	}

	return ps
}

type proposalStatus struct {
	YesVotes     memberstore.MembersByTier
	NoVotes      memberstore.MembersByTier
	AbstainVotes memberstore.MembersByTier
	AllVotes     memberstore.MembersByTier

	Accepted bool
	Denied   bool

	DeniedReason string

	TiersAllowedToVote []string
}

func getMembers(cur realm) memberstore.MembersByTier {
	return memberstore.Get(0, cur)
}

func newEmptyVoteStore() memberstore.MembersByTier {
	mbt := memberstore.NewMembersByTier()
	mbt.SetTier(memberstore.T1)
	mbt.SetTier(memberstore.T2)
	mbt.SetTier(memberstore.T3)
	return mbt
}

func newProposalStatus(allowedToVote []string) *proposalStatus {
	return &proposalStatus{
		YesVotes:           newEmptyVoteStore(),
		NoVotes:            newEmptyVoteStore(),
		AbstainVotes:       newEmptyVoteStore(),
		AllVotes:           newEmptyVoteStore(),
		TiersAllowedToVote: allowedToVote,
	}
}

// totalPower computes the total voting power dynamically from current members
// rather than using a snapshot. See https://github.com/gnolang/gno/pull/5271#discussion_r2952523023
//
// Non-crossing: rlm is threaded into the crossing getMembers(cross(rlm))
// call. The proposalStatus methods that compose this (votePowerPercent,
// YesPercent etc., String) all take `_ int, rlm realm` for the same reason.
// @ requires ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
// @ ensures  ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
func (ps *proposalStatus) totalPower(_ int, rlm realm) float64 {
	members := getMembers(cross(rlm))
	var tp float64
	// @ invariant ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote) && 0 <= i_range
	for _, tn := range ps.TiersAllowedToVote {
		power := memberstore.GetTierPower(tn, members)
		tp += power * float64(members.GetTierSize(tn))
	}
	return tp
}

// @ requires ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
// @ ensures  ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
func (ps *proposalStatus) votePowerPercent(_ int, rlm realm, votes memberstore.MembersByTier) float64 {
	members := getMembers(cross(rlm))
	var vp float64
	memberstore.IterateTiers(func(tn string, tier memberstore.Tier) bool {
		power := memberstore.GetTierPower(tn, members)
		ts := votes.GetTierSize(tn)
		vp = vp + (power * float64(ts))
		return false
	})
	tp := ps.totalPower(0, rlm)
	if tp == 0 {
		return 0
	}
	return (vp / tp) * 100
}

// @ requires reads(ps.YesVotes) && ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
// @ ensures  reads(ps.YesVotes) && ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
func (ps *proposalStatus) YesPercent(_ int, rlm realm) float64 {
	return ps.votePowerPercent(0, rlm, ps.YesVotes)
}

// @ requires reads(ps.NoVotes) && ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
// @ ensures  reads(ps.NoVotes) && ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
func (ps *proposalStatus) NoPercent(_ int, rlm realm) float64 {
	return ps.votePowerPercent(0, rlm, ps.NoVotes)
}

// @ requires reads(ps.AbstainVotes) && ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
// @ ensures  reads(ps.AbstainVotes) && ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
func (ps *proposalStatus) AbstainPercent(_ int, rlm realm) float64 {
	return ps.votePowerPercent(0, rlm, ps.AbstainVotes)
}

// @ requires ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
// @ ensures  ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote)
func (ps *proposalStatus) IsAllowed(tier string) bool {
	// @ invariant ownsAll(ps.TiersAllowedToVote) && len(ps.TiersAllowedToVote) <= cap(ps.TiersAllowedToVote) && 0 <= i_range
	for _, ta := range ps.TiersAllowedToVote {
		if ta == tier {
			return true
		}
	}

	return false
}

func StringifyProposal(p *dao.Proposal) string {
	out := ufmt.Sprintf(`
### Title: %s

### Proposed by: %s

%s
`, p.Title(), p.Author(), p.Description())

	if p.ExecutorString() != "" {
		out += ufmt.Sprintf(`
This proposal contains the following metadata:

%s
`, p.ExecutorString())
	}

	// Disclosed independently of the metadata string, and escaped, for the
	// same reasons as render.renderProposalPage.
	if cr := sanitize.InlineCode(strings.TrimSpace(clampField(p.ExecutorCreationRealm(), maxRenderedRealm))); cr != "" {
		out += ufmt.Sprintf("\nExecutor created in: %s\n", cr)
	}

	return out
}


type FilterByTier struct {
	Tier string
}

func NewFilterByTier(tier string) FilterByTier {
	return FilterByTier{Tier: tier}
}

type render struct {
	relativeRealmPath string
	router            *mux.Router
	pssPager          *pager.Pager
}


// Attacker-controlled strings are clamped before they reach the sanitizer, so
// escaping costs a bounded constant rather than scaling with input.
//
// Sanitizing runs ~11,310 gas/byte (InlineCode) against ~31 for the raw
// concatenation it replaced, and Render is reachable unauthenticated through
// vm/qrender under maxGasQuery = 3_000_000_000. ExecutorCreationRealm is
// dispatched through the public dao.Executor interface, so a hostile executor
// computes it per call while storing almost nothing. Measured on the real
// render path: a 250KB value costs 2,839,117,770 gas unclamped against
// 18,749,984 clamped. 250KB is just under the cap; about 265KB crosses it
// (3,008,818,394), and past that the page cannot be rendered at all by
// anyone. Choosing the larger number costs the attacker nothing, since the
// value is computed per call and almost nothing is stored. Removing that
// amplification is the point of this file.
//
// It does NOT make the page safe, and nothing here should be read as claiming
// so. The executor's method body runs inside the same query and is unbounded:
// an executor that simply burns CPU before returning a short string still
// renders the proposal page permanently un-queryable, for a few hundred bytes
// of on-chain storage. That predates this change — Render has always called
// ExecutorString() and ExecutorCreationRealm() through the public interface —
// and bounding it needs a gas budget around executor dispatch, not a clamp.
const (
	// A realm path. The longest deployable realm path in examples/ is 35 bytes
	// (gno.land/r/gov/dao/treasury/test/v0), so this leaves about seven times
	// the room anything real needs. A hostile executor returns any length it
	// likes, which is the reason to clamp at all. It is headroom, not a
	// guarantee: the package-path grammar puts no ceiling on how many segments
	// a path may have, so a deeply nested realm could still be cut. That costs
	// a truncation marker on the page and nothing else.
	maxRenderedRealm = 256
	// "execution failed: " plus an executor's error message. Also bounds what
	// govdao.gno stores, so the realm never holds a reason it cannot show.
	maxRenderedReason = 1024
	// A strconv error that echoes the caller's own path segment. Everything in
	// it is fixed text except the quoted segment, whose length the caller picks.
	maxRenderedError = 256
	// A proposal title. The longest in examples/ is about 40 bytes, so this is
	// roughly nine times anything real, and long for a heading. Titles are
	// escaped on both the proposal page and the list page, and the list page
	// escapes one per proposal shown, so this is the bound that keeps a single
	// oversized title from pricing the whole list out of the query cap.
	maxRenderedTitle = 512
	// A Payment's String(). The canonical impls render a coin set or an
	// amount plus a token key, then " to " and a bech32 address; a coin set
	// is bounded by the number of denoms a proposer cares to list and each
	// denom's length is unbounded, which is the reason to clamp at all.
	maxRenderedPayment = 512
)

// Always clamp first — before escaping, and before any other pass over the
// value. Trimming used to run before the clamp, which meant it walked every
// byte the executor returned: 250KB of spaces cost 1,368,719,824 gas to render
// nothing, and 560KB cost 3,048,904,520, past the query cap. Clamping first
// bounds that scan and brought the same 560KB down to 16,657,792.
//
// Never clamp after escaping either. The escapers size their wrapper
// from the string they are handed — InlineCode picks a fence long enough to
// outscan the backticks it can see. Cutting a value that has already been
// escaped can slice the closing fence off and leave the span hanging open,
// which is worse than not clamping at all. Both call sites read
// InlineCode(clampField(...)) for that reason, and the enormous-value case in
// filetests/executor_disclosure_filetest.gno fails if the two are swapped.
//
// clampField cuts s to at most max bytes, backing off to a rune boundary so a
// well-formed multi-byte character is not split, and marks the result so a
// reader can tell it was cut. Input that is already invalid UTF-8 can still
// leave a dangling lead byte; the sanitizer tolerates that. The marker avoids markdown punctuation:
// these values are escaped downstream, and parentheses would come back as
// "\(truncated\)".
func clampField(s string, max int) string {
	if len(s) <= max {
		return s
	}

	end := max
	// UTF-8 continuation bytes are 0b10xxxxxx.
	// @ invariant end <= max && end < len(s)
	for end > 0 && s[end]&0xC0 == 0x80 {
		end--
	}

	return s[:end] + "… truncated"
}
