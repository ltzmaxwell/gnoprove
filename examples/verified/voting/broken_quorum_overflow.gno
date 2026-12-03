package voting

// @ invariant Proposal(p): p.totalVoters >= 0 && p.yes >= 0 && p.no >= 0 && p.yes + p.no <= p.totalVoters && (p.closed || !p.closed)
type Proposal struct {
	totalVoters int64
	yes         int64
	no          int64
	closed      bool
}

func (p *Proposal) VoteYes() bool {
	// BUG: omits p.yes + p.no < p.totalVoters check, allowing ballot stuffing!
	if p.closed {
		return false
	}
	p.yes++
	return true
}
