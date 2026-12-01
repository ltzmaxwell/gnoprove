// Verbatim from gno.land/p/demo/gnorkle/feed/v0 (value.gno) but for `// @`
// lines. A published value: the string and the time it was published.
package feed

import "time"

// Value represents a value published by a feed. The `Time` is when the value was published.
type Value struct {
	String string
	Time   time.Time
}
