// Verbatim from gno.land/p/demo/gnorkle/storage/simple/v0 (storage.gno) but
// for the `// @` lines.
package simple

import (
	"time"

	"gno.land/p/demo/gnorkle/feed/v0"
	"gno.land/p/demo/gnorkle/storage/v0"
)

// Storage is simple, bounded storage for published feed values.
type Storage struct {
	values    []feed.Value
	maxValues uint
}

// NewStorage creates a new Storage with the given maximum number of values.
// If maxValues is 0, the storage is bounded to a size of one. If this is not desirable,
// then don't provide a value of 0.
// @ ensures result != nil && owns(result.values) && owns(result.maxValues)
// @ ensures maxValues == 0 ==> result.maxValues == 1
// @ ensures maxValues != 0 ==> result.maxValues == maxValues
func NewStorage(maxValues uint) *Storage {
	if maxValues == 0 {
		maxValues = 1
	}

	return &Storage{
		maxValues: maxValues,
	}
}

// Put adds a new value to the storage. If the storage is full, the oldest value
// is removed. If maxValues is 0, the storage is bounded to a size of one.
// @ requires s != nil && owns(s.maxValues) && ownsAll(s.values) && s.maxValues >= 1
// @ ensures  owns(s.maxValues) && ownsAll(s.values)
// @ ensures  len(s.values) >= 1 && len(s.values) <= s.maxValues
// @ ensures  result == nil && s.values[len(s.values)-1].String == value
func (s *Storage) Put(value string) error {
	if s == nil {
		return storage.ErrUndefined
	}

	s.values = append(s.values, feed.Value{String: value, Time: time.Now()})
	if uint(len(s.values)) > s.maxValues {
		s.values = s.values[1:]
	}

	return nil
}

// GetLatest returns the most recently added value, or an empty value if none exist.
// A value receiver's slice element has no statable read share.
// @ ensures len(s.values) == 0 ==> result.String == ""
// @ ensures len(s.values) > 0 ==> result == s.values[len(s.values)-1]
func (s Storage) GetLatest() feed.Value {
	if len(s.values) == 0 {
		return feed.Value{}
	}

	return s.values[len(s.values)-1]
}

// GetHistory returns all values in the storage, from oldest to newest.
// @ ensures result == s.values
func (s Storage) GetHistory() []feed.Value {
	return s.values
}
