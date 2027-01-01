package runcheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Every stored translation must be read whole: an unread form would hide what
// it says from the run check.
func TestReadsEveryStoredFile(t *testing.T) {
	n := 0
	for _, d := range []string{"testdata", "docs", "fp", "examples", "corpus"} {
		filepath.WalkDir(filepath.Join("..", d), func(p string, e fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(p) != ".vpr" {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			n++
			if _, err := Parse(string(b)); err != nil {
				t.Errorf("%s: %v", p, err)
			}
			return nil
		})
	}
	if n < 500 {
		t.Fatalf("only %d files read", n)
	}
	t.Logf("%d files", n)
}

// A field whose address is taken holds a cell, and the cell holds the value.
func TestCelledFields(t *testing.T) {
	p, err := Parse("field B_V: Ref\nfield B_W: Ref\nfield ptr_Ref: Ref\nmethod m(b: Ref)\n{\n  b.B_V.ptr_Ref := null\n  b.B_W := null\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if !p.Celled["B_V"] || p.Celled["B_W"] {
		t.Errorf("celled fields = %v, want B_V alone", p.Celled)
	}
}

// A statement may open with a bracket: it is no call of the line before.
func TestBracketOnTheNextLine(t *testing.T) {
	p, err := Parse("field f: Int\nmethod m(a: Ref, b: Ref)\n{\n  assert a != null\n  (a == b ? a : b).f := 5\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(p.Methods["m"].Code); n != 2 {
		t.Errorf("read %d statements, want 2", n)
	}
}
