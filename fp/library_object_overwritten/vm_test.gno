package loo170

import (
	"testing"
	"regexp"
)

func TestLibraryObjectOverwritten(cur realm, t *testing.T) {
	a, b := regexp.MustCompile("a"), regexp.MustCompile("b")
	Reg(cross(cur), a)
	*a = *b
	if got := Pattern(); got != "b" {
		t.Fatal("got", got, "want", "b")
	}
}
