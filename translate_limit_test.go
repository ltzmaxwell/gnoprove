package main

import (
	"strings"
	"testing"
	"time"
)

// TestTranslateLimitFires swaps the translation body for one that blocks and
// proves translatePackage returns a timeout error promptly instead of hanging
// (boards2's front-end spun hours before the bound). The swapped body never
// runs the real translator, so it needs no gno checkout.
func TestTranslateLimitFires(t *testing.T) {
	t.Setenv("GNOPROVE_TRANSLATE_TIMEOUT", "50ms")
	prev := translateDo
	translateDo = func([]string, bool) (string, *translator, error) {
		time.Sleep(time.Hour)
		return "", nil, nil
	}
	defer func() { translateDo = prev }()

	start := time.Now()
	_, _, err := translatePackage([]string{"a.gno", "b.gno"}, false)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("translatePackage took %s under a 50ms limit", d)
	}
	if err == nil || !strings.Contains(err.Error(), "did not finish") {
		t.Errorf("err = %v, want a did-not-finish timeout", err)
	}
}

// TestTranslateLimitInactive proves the wrapper returns the body's result when
// it finishes in time, so the common path is unchanged.
func TestTranslateLimitInactive(t *testing.T) {
	t.Setenv("GNOPROVE_TRANSLATE_TIMEOUT", "5s")
	prev := translateDo
	translateDo = func([]string, bool) (string, *translator, error) {
		return "vpr", nil, nil
	}
	defer func() { translateDo = prev }()

	vpr, tr, err := translatePackage([]string{"a.gno"}, false)
	if err != nil || vpr != "vpr" || tr != nil {
		t.Errorf("got (%q, %v, %v), want (\"vpr\", nil, nil)", vpr, tr, err)
	}
}
