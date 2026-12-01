// Verbatim from gno.land/p/demo/gnorkle/ingester/v0 (errors.gno) but for
// `// @` lines. A sentinel error: no function or state to contract.
package ingester

import "errors"

var ErrUndefined = errors.New("ingester undefined")
