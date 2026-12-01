package emitnothing

import (
	"chain"
	"testing"
)

// TestClauseHoldsOnTheMachine restates the clause-less assumption:
// a package variable and a heap field keep their values across Emit.
func TestClauseHoldsOnTheMachine(t *testing.T) {
	// assume func chain.Emit(typ string, attrs ...string)
	if chain.Emit("e", "k", "v"); Changed() != "" {
		t.Errorf("chain.Emit changed the %s", Changed())
	}
}
