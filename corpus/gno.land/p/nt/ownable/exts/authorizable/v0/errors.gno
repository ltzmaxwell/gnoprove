// Verbatim from gno.land/p/nt/ownable/exts/authorizable/v0 (authorizable.gno,
// errors.gno) but for `// @` lines: the whole package. Proved: a caller is on
// the auth list only if the superuser put it there, and only it may remove one.
package authorizable

import "errors"

var (
	ErrNotInAuthList = errors.New("authorizable: caller is not in authorized list")
	ErrNotSuperuser  = errors.New("authorizable: caller is not superuser")
	ErrAlreadyInList = errors.New("authorizable: address is already in authorized list")
)
