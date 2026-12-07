package proposal

// @ ensures true
func NewValidatorProposalRequest(cur realm, addr address) dao.ProposalRequest

// @ ensures true
func ProposeNewInstructionsProposalRequest(cur realm, newInstructions string) dao.ProposalRequest

// @ ensures true
func ProposeAuthorityRotationProposalRequest(cur realm, newContractPath string) dao.ProposalRequest

// @ ensures true
func ProposeNewMinFeeProposalRequest(cur realm, newMinFee int64) dao.ProposalRequest
