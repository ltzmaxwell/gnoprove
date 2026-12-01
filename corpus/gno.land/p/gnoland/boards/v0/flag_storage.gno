package boards

// @ use "bptree/map"

import (
	"strings"

	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/ufmt/v0"
)

type (
	// Flag defines a type for post flags
	Flag struct {
		// User is the user that flagged the post.
		User address

		// Reason is the reason that describes why post is flagged.
		Reason string
	}

	// FlagIterFn defines a function type to iterate post flags.
	FlagIterFn func(Flag) bool

	// FlagStorage defines an interface for storing posts flagging information.
	FlagStorage interface {
		// Exists checks if a flag from a user exists
		Exists(address) bool

		// Add adds a new flag from a user.
		Add(Flag) error

		// Remove removes a user flag.
		Remove(address) (removed bool)

		// Size returns the number of flags in the storage.
		Size() int

		// Iterate iterates post flags.
		// To reverse iterate flags use a negative count.
		// If the callback returns true, the iteration is stopped.
		Iterate(start, count int, fn FlagIterFn) bool
	}
)

// NewFlagStorage creates a new storage for post flags.
// The new storage uses an AVL tree to store flagging info.
// @ ensures result != nil
func NewFlagStorage() FlagStorage {
	return &flagStorage{bptree.NewBPTree32()}
}

type flagStorage struct {
	flags *bptree.BPTree // address -> string(reason)
}

// Exists checks if a flag from a user exists
// @ requires reads(BTree(s.flags))
// @ ensures  reads(BTree(s.flags))
func (s flagStorage) Exists(addr address) bool {
	return s.flags.Has(addr.String())
}

// Add adds a new flag from a user.
// It fails if a flag from the same user exists.
// @ requires reads(BTree(s.flags))
// @ ensures  reads(BTree(s.flags))
// @ ensures  result == nil ==> f.User.IsValid()
func (s *flagStorage) Add(f Flag) error {
	if !f.User.IsValid() {
		return ufmt.Errorf("post flagging error, invalid user address: %s", f.User)
	}

	k := f.User.String()
	if s.flags.Has(k) {
		return ufmt.Errorf("flag from user already exists: %s", f.User)
	}

	s.flags.Set(k, strings.TrimSpace(f.Reason))
	return nil
}

// Remove removes a user flag.
// @ requires reads(BTree(s.flags))
// @ ensures  reads(BTree(s.flags))
func (s *flagStorage) Remove(addr address) bool {
	_, removed := s.flags.Remove(addr.String())
	return removed
}

// Size returns the number of flags in the storage.
// @ requires reads(BTree(s.flags))
// @ ensures  reads(BTree(s.flags)) && result >= 0
func (s flagStorage) Size() int {
	return s.flags.Size()
}

// Iterate iterates post flags.
// To reverse iterate flags use a negative count.
// If the callback returns true, the iteration is stopped.
// @ requires reads(BTree(s.flags))
// @ ensures  reads(BTree(s.flags))
func (s flagStorage) Iterate(start, count int, fn FlagIterFn) bool {
	if count < 0 {
		return s.flags.ReverseIterateByOffset(start, -count, func(k string, v any) bool {
			return fn(Flag{
				User:   address(k),
				Reason: v.(string),
			})
		})
	}

	return s.flags.IterateByOffset(start, count, func(k string, v any) bool {
		return fn(Flag{
			User:   address(k),
			Reason: v.(string),
		})
	})
}
