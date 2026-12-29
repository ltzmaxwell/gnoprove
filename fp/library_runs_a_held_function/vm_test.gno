package lrahf153

import (
	"testing"

	"gno.land/p/nt/mux/v0"
)

func TestLibraryRunsAHeldFunction(t *testing.T) {
	r := mux.NewRouter()
	r.HandleFunc("go", func(*mux.ResponseWriter, *mux.Request) { Bump() })
	if got := Look(r, "go"); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
