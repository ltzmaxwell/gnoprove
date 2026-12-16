package main

import (
	"strings"
	"testing"
)

// TestBlankLineBeforeFunc: a blank line between a `// @` block and the func
// it documents must not drop the spec. The upward walk stops only at a
// non-blank, non-`// @` line.
func TestBlankLineBeforeFunc(t *testing.T) {
	got, refused := translateSrc(t, `package p

type Container struct{ A int }

// @ requires owns(c.A)

// @ ensures  owns(c.A) && c.A == old(c.A) + 1 && result == c

func (c *Container) Touch() *Container {
	c.A += 1
	return c
}
`)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	for _, want := range []string{
		"requires acc(c.Container_A)\n",
		"ensures acc(c.Container_A) && c.Container_A == old(c.Container_A) + 1 && res0 == c\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// TestCommentStillEndsSpec: skipping blank lines must not skip a real
// comment; it still ends the annotation block, so the spec above it is not
// attributed to the func below it -- and, read by nothing, it is refused.
func TestCommentStillEndsSpec(t *testing.T) {
	got, refused := translateSrc(t, `package p

type Container struct{ A int }

// @ requires owns(c.A)

// a regular comment, not part of the contract
func (c *Container) Touch() *Container {
	c.A += 1
	return c
}
`)
	if len(refused) != 1 || !strings.Contains(refused[0], "5: the contract line `requires owns(c.A)` is attached to nothing") {
		t.Fatalf("the detached clause is not refused: %v", refused)
	}
	if strings.Contains(got, "requires acc(c.Container_A)") {
		t.Errorf("spec leaked past a comment into Touch:\n%s", got)
	}
}
