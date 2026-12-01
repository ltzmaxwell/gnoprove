// Verbatim from gno.land/r/sys/params (fee_collector.gno) but for `// @` lines.
package params

import (
	"gno.land/r/gov/dao"
)

// @ ensures true
func NewSetFeeCollectorRequest(cur realm, addr address) dao.ProposalRequest {
	return NewSysParamStringPropRequest(cur,
		"auth", "p", "fee_collector",
		addr.String(),
	)
}
