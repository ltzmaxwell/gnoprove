// Verbatim from gno.land/p/demo/gnorkle/feed/v0 (errors.gno) but for `// @`
// lines. A sentinel error: no function or state to contract.
package feed

import "errors"

var ErrUndefined = errors.New("undefined feed")
