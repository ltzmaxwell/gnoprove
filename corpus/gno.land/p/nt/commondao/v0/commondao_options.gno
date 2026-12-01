package commondao

// Verbatim from gno.land/p/nt/commondao/v0 (commondao_options.gno) but for
// `// @` lines. An option is a closure: building one does nothing to the DAO,
// so the only thing to promise is that it is there.

// Option configures the CommonDAO.
type Option func(*CommonDAO)

// WithID assigns a unique identifier to the DAO.
// @ ensures result != nil
func WithID(id uint64) Option {
	return func(dao *CommonDAO) {
		dao.id = id
	}
}

// WithName assigns a name to the DAO.
// @ ensures result != nil
func WithName(name string) Option {
	return func(dao *CommonDAO) {
		dao.name = name
	}
}

// WithPurpose assigns a purpose to the DAO. Purpose and description
// together form the DAO's Charter (docs/CONSTITUTION.md :1485).
// @ ensures result != nil
func WithPurpose(purpose string) Option {
	return func(dao *CommonDAO) {
		dao.purpose = purpose
	}
}

// WithDescription assigns a description to the DAO.
// @ ensures result != nil
func WithDescription(description string) Option {
	return func(dao *CommonDAO) {
		dao.description = description
	}
}

// WithAddress assigns a treasury address to the DAO. Hosting realms
// derive it, typically as a realm sub-identity address
// (chain.DerivePkgSubAddr) so each DAO owns a distinct account.
// @ ensures result != nil
func WithAddress(addr address) Option {
	return func(dao *CommonDAO) {
		dao.addr = addr
	}
}

// WithParent assigns a parent DAO and registers the DAO as one of the
// parent's children, keeping both sides of the tree wired in one step.
// @ ensures result != nil
func WithParent(p *CommonDAO) Option {
	return func(dao *CommonDAO) {
		dao.parent = p
		if p != nil {
			p.children.Append(dao)
		}
	}
}

// WithCouncilMember assigns a council member to the DAO.
// @ ensures result != nil
func WithCouncilMember(addr address) Option {
	return func(dao *CommonDAO) {
		dao.council.Add(addr)
	}
}

// WithProposalKind registers a proposal kind on the DAO.
// It panics when the kind is nil, has an empty name, or its name is
// already registered.
//
// The package ships one concrete kind, ExecutionKind; seed it with
// WithProposalKind(ExecutionKind{}).
// @ ensures result != nil
func WithProposalKind(k ProposalKind) Option {
	return func(dao *CommonDAO) {
		if err := dao.RegisterKind(k); err != nil {
			panic(err)
		}
	}
}
