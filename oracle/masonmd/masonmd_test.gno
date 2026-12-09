package masonmdoracle

import (
	"testing"

	"gno.land/p/mason/md/v0"
)

func TestMasonMDContracts(t *testing.T) {
	// assume func md.Link(text string, url string, title ...string) string
	if got := md.Link("Gno", "https://gno.land"); len(got) < 4 {
		t.Fatalf("Link(%q, %q) = %q", "Gno", "https://gno.land", got)
	}
	if got := md.Link("Gno", "https://gno.land", "title"); len(got) < 4 {
		t.Fatalf("Link with title = %q", got)
	}
}
