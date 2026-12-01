package poa

import (
	"errors"

	"gno.land/p/nt/bptree/v0"
	"gno.land/p/sys/validators/v0"
)

// Verbatim from gno.land/p/nt/poa/v0 (poa.gno, option.gno) but for `// @`
// lines. PoA has no owner and checks no caller: who may
// add or remove a validator is its user's to decide (r/sys/validators/v2
// gates it on a GovDAO executor). Proved: a validator AddValidator returns
// with power is the one asked for, and a zero power never yields one.
// The bptree is not modelled, so membership is not claimed, and the reads that
// assert a stored value is a Validator are left out (RemoveValidator,
// GetValidator, GetValidators), as is WithInitialSet, whose escaping literal
// holds a slice its caller keeps, and NewPoA: each option is a call through a
// function value, after which the model forgets the slice of options.

var ErrInvalidVotingPower = errors.New("invalid voting power")

type PoA struct {
	validators *bptree.BPTree // address -> validators.Validator
}

// @ requires reads(p.validators)
// @ ensures  reads(p.validators)
// @ ensures  power == 0 ==> result.VotingPower == 0
// @ ensures  result.VotingPower == 0 || (result2 == nil && result.Address == address_XXX && result.PubKey == pubKey && result.VotingPower == power)
func (p *PoA) AddValidator(address_XXX address, pubKey string, power uint64) (validators.Validator, error) {
	// Validate that the operation is a valid call.
	// Check if the validator is already in the set
	if p.IsValidator(address_XXX) {
		return validators.Validator{}, validators.ErrValidatorExists
	}

	// Make sure the voting power > 0
	if power == 0 {
		return validators.Validator{}, ErrInvalidVotingPower
	}

	v := validators.Validator{
		Address:     address_XXX,
		PubKey:      pubKey, // TODO: in the future, verify the public key
		VotingPower: power,
	}

	// Add the validator to the set
	p.validators.Set(address_XXX.String(), v)

	return v, nil
}

// @ requires reads(p.validators)
// @ ensures  reads(p.validators)
func (p *PoA) IsValidator(address_XXX address) bool {
	return p.validators.Has(address_XXX.String())
}

type Option func(*PoA)
