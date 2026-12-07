package realmpathoracle

import (
	"testing"

	"gno.land/p/moul/realmpath/v0"
)

func TestRealmpathOracle(t *testing.T) {
	// assume func realmpath.Parse(rawPath string) *realmpath.Request
	//   ensures result != nil && acc(result.Path, wildcard) && acc(result.Realm, wildcard)
	if r := realmpath.Parse("hello/world?foo=bar"); r == nil || r.Path != "hello/world" {
		t.Fatalf("Parse returned nil or wrong Path: %v", r)
	}
	if r := realmpath.Parse(""); r == nil || r.Path != "" {
		t.Fatalf("Parse empty returned nil or wrong Path: %v", r)
	}
}
