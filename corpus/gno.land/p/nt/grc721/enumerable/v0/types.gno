// Verbatim from gno.land/p/nt/grc721/enumerable/v0 (types.gno, token.gno) but
// for `// @` lines: the whole package. Proved: the index trees and the id
// slice move together, so a live id is the one place its index says it is.
package enumerable

// @ use "avl/map" storage
// @ use "std/address"

import (
	"errors"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/grc721/v0"
)

var ErrIndexOutOfRange = errors.New("index out of range")

// Stored by pointer so in-place swap-and-pop updates persist.
type tokenList struct {
	ids []grc721.TokenID
}

type storage struct {
	allTokens  []grc721.TokenID
	allIndex   avl.Tree // grc721.TokenID -> int (position in allTokens)
	owned      avl.Tree // owner address -> *tokenList
	ownedIndex avl.Tree // grc721.TokenID -> int (position within its owner list)
	owner      avl.Tree // grc721.TokenID -> owner address
}

type Enumerable struct {
	core *grc721.Token
	st   *storage
}

type Ledger struct {
	core *grc721.Token
	st   *storage
}

var _ grc721.Extension = (*Ledger)(nil)

var _ grc721.ExtensionView = (*Enumerable)(nil)
