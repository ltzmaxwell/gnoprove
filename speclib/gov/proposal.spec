// Opt-in contracts for GovDAO proposal and executor builders in gno.land/r/gov/dao
// used by system and governance realms (r/sys/names, r/sys/cla, etc.).
assume func dao.NewSimpleExecutor(a0 int, rlm realm, callback func(realm) error, description string) *dao.SimpleExecutor
  ensures result != nil

assume func dao.NewProposalRequest(title string, description string, executor dao.Executor) dao.ProposalRequest

assume func dao.NewProposalRequestWithFilter(title string, description string, executor dao.Executor, filter dao.Filter) dao.ProposalRequest

assume func dao.NewUpdateRequest(d dao.DAO, allowedDAOs []string) dao.UpdateRequest

assume func dao.UpdateImpl(cur realm, r dao.UpdateRequest)
