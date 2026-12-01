// Verbatim from gno.land/p/demo/gnorkle/gnorkle/v0 (storage.gno) but for
// `// @` lines. Storage keeps a feed's latest value and its history.
package gnorkle

import "gno.land/p/demo/gnorkle/feed/v0"

// Storage defines how published feed values should be read
// and written.
type Storage interface {
	Put(value string) error
	GetLatest() feed.Value
	GetHistory() []feed.Value
}
