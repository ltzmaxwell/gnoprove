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
