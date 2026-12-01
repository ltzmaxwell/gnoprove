package errors_new

import (
	"errors"
	"testing"
)

// Declared the way every package declares its errors: the premise is about
// a package-level variable, initialised before any test runs.
var errDeclared = errors.New("grc20: cannot transfer to self")

// Empty, short, long, and messages the excerpts under testdata/ use.
var samples = []string{
	"",
	"x",
	"grc20: insufficient balance",
	"ownable: unauthorized",
	"checkpoint: overflow",
	"a message long enough that no implementation could intern it as a constant of the runtime",
}

// TestClausesHoldOnTheMachine restates `ErrX is not nil (errors.New never
// returns it)`, the premise calls.go records.
func TestClausesHoldOnTheMachine(t *testing.T) {
	if errDeclared == nil {
		t.Errorf("a package-level errors.New value is nil")
	}
	for _, s := range samples {
		// assume func errors.New(text string) error
		//   ensures result != nil
		if errors.New(s) == nil {
			t.Errorf("errors.New(%q) returned nil", s)
		}
	}
}
