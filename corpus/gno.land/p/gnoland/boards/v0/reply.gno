package boards

import (
	"errors"
	"strings"
	"time"

	"gno.land/p/nt/ufmt/v0"
)

// NewReply creates a new reply to a thread or another reply.
// @ requires parent != nil ==> reads(parent.ID) && reads(parent.ThreadID) && reads(parent.Board)
// @ ensures parent == nil ==> result == nil && result2 != nil
// @ ensures parent != nil && result2 == nil ==> result != nil && result.ParentID == parent.ID && result.ThreadID == parent.ThreadID
func NewReply(parent *Post, creator address, body string) (*Post, error) {
	if parent == nil {
		return nil, errors.New("reply requires a parent thread or reply")
	}

	if parent.ThreadID == 0 {
		return nil, errors.New("parent has no thread ID assigned")
	}

	if parent.Board == nil {
		return nil, errors.New("parent has no board assigned")
	}

	if !creator.IsValid() {
		return nil, ufmt.Errorf("invalid reply creator address: %s", creator)
	}

	body = strings.TrimSpace(body)
	if body == "" {
		return nil, errors.New("reply body is required")
	}

	id := parent.Board.ThreadsSequence.Next()
	return &Post{
		ID:        id,
		ParentID:  parent.ID,
		ThreadID:  parent.ThreadID,
		Board:     parent.Board,
		Body:      body,
		Replies:   NewPostStorage(),
		Flags:     NewFlagStorage(),
		Creator:   creator,
		CreatedAt: time.Now(),
	}, nil
}

// MustNewReply creates a new reply or panics on error.
// @ requires parent != nil ==> reads(parent.ID) && reads(parent.ThreadID) && reads(parent.Board)
// @ ensures result != nil
func MustNewReply(parent *Post, creator address, body string) *Post {
	p, err := NewReply(parent, creator, body)
	if err != nil {
		panic(err)
	}
	return p
}
