package hub

import (
	"gno.land/p/gnoland/boards/v0"
)

// Flag defines a type for thread and comment flags.
type Flag struct {
	// user is the user that flagged.
	user address

	// reason is the reason for flagging.
	reason string
}

// User returns the user that flagged.
// @ ensures result == f.user
func (f Flag) User() address { return f.user }

// Reason returns the reason for flagging.
// @ ensures result == f.reason
func (f Flag) Reason() string { return f.reason }

// NewSafeFlag creates a safe flag.
// @ ensures result.user == ref.User && result.reason == ref.Reason
func NewSafeFlag(ref boards.Flag) Flag {
	return Flag{
		user:   ref.User,
		reason: ref.Reason,
	}
}
