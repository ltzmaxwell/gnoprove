package rulevariablefromaliteralsresult

import "testing"

func TestPoke(t *testing.T) {
	was := cfg.n
	Poke()
	if was != 1 || cfg.n != 999 {
		t.Fatalf("cfg.n goes from %d to %d, want 1 to 999", was, cfg.n)
	}
}
