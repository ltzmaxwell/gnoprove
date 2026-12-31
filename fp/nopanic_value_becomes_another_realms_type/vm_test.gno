package nopanicvaluebecomesanotherrealmstype

import "testing"

// PANICS: illegal conversion to external realm type
func TestVar(t *testing.T) { Var() }

// PANICS: illegal conversion to external realm type
func TestSet(t *testing.T) { Set() }

// PANICS: illegal conversion to external realm type
func TestRet(t *testing.T) { Ret() }
