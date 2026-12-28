// Excerpt from r/nt/commondao/v0 (proposal_council.gno), verbatim outside
// `// @`. Executor hands the method value p.execute to commondao, an import
// with no contract for it, so execute escapes: it is proved as an entry,
// and nothing here needs an annotation.
package commondao

import (
	"time"

	"gno.land/p/nt/commondao/v0"
)

type councilUpdatePropDefinition struct {
	dao             *commondao.CommonDAO
	toAdd, toRemove []address
}

func (councilUpdatePropDefinition) Title() string               { return "Council Update" }
func (councilUpdatePropDefinition) VotingPeriod() time.Duration { return time.Hour * 24 * 7 }

func (councilUpdatePropDefinition) Threshold() commondao.Threshold {
	return commondao.ThresholdSupermajority
}

func (p councilUpdatePropDefinition) Executor() commondao.ExecFunc {
	return p.execute
}

func (p councilUpdatePropDefinition) execute(_ int, sub realm) error {
	return p.dao.UpdateCouncil(p.toAdd, p.toRemove)
}
