package voting

// @ invariant Proposal(p): p.totalVoters >= 0 && p.yes >= 0 && p.no >= 0 && p.yes + p.no <= p.totalVoters && (p.closed || !p.closed)
type Proposal struct {
	totalVoters int64
	yes         int64
	no          int64
	closed      bool
}

// @ requires totalVoters >= 0
// @ ensures  result != nil && result.totalVoters == totalVoters && result.yes == 0 && result.no == 0 && !result.closed
func NewProposal(totalVoters int64) *Proposal {
	return &Proposal{totalVoters: totalVoters}
}

// @ ensures result ==> !old(p.closed) && p.yes == old(p.yes) + 1 && p.no == old(p.no)
// @ ensures !result ==> p.yes == old(p.yes) && p.no == old(p.no)
func (p *Proposal) VoteYes() bool {
	if p.closed || p.yes+p.no >= p.totalVoters {
		return false
	}
	p.yes++
	return true
}

// @ ensures result ==> !old(p.closed) && p.no == old(p.no) + 1 && p.yes == old(p.yes)
// @ ensures !result ==> p.yes == old(p.yes) && p.no == old(p.no)
func (p *Proposal) VoteNo() bool {
	if p.closed || p.yes+p.no >= p.totalVoters {
		return false
	}
	p.no++
	return true
}

// @ ensures p.closed && p.yes == old(p.yes) && p.no == old(p.no)
func (p *Proposal) Close() {
	p.closed = true
}

// @ ensures result == (p.closed && p.yes > p.no)
func (p *Proposal) Passed() bool {
	return p.closed && p.yes > p.no
}
