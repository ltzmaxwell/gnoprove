// Verbatim from gno.land/p/demo/gnorkle/storage/v0 (errors.gno): the package
// declares only this sentinel, so it has no function to annotate.
package storage

import "errors"

var ErrUndefined = errors.New("undefined storage")
