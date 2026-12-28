package wsfo169

import (
	"testing"
)

func TestWholeStructFromOutside(t *testing.T) {
	if got := F(func(t *T) { *t = *New(5) }); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
