package main

import (
	"strings"
	"testing"
)

// A result that is a struct VALUE is an ADT in Viper: the forget's guard
// must not test it against null or ask a ticket for a part read out of it.
// Both are ill-typed, and Silicon crashed on them, losing the whole file.
func TestForgetGuardSkipsValueSteps(t *testing.T) {
	got, _ := translateSrc(t, `package p

type Op struct{ N int }

type P struct {
	Path string
	Ops  []Op
}

var hook func()

func Mk(path string) (P, error) {
	return P{Path: path}, nil
}

func Diff(path string) (P, error) {
	hook()
	return Mk(path)
}
`)
	if !strings.Contains(got, "res0.P_v_Ops.slice_arr") {
		t.Fatalf("the forget over res0's elements is gone; the test no longer reaches the guard:\n%s", got)
	}
	for _, bad := range []string{"res0 != null", "perm(res0.P_v_Ops)"} {
		if strings.Contains(got, bad) {
			t.Errorf("guard treats the value res0 as a reference: %q", bad)
		}
	}
}
