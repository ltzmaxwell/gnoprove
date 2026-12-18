package main

import (
	"testing"
	"time"
)

// Slots bound provers across processes: with every slot held, a second
// taker waits; a released slot is taken again.
func TestProverSlotsAreExclusive(t *testing.T) {
	t.Setenv("GNOPROVE_SLOT_DIR", t.TempDir())
	t.Setenv("GNOPROVE_SLOTS", "2")
	a, ra := acquireProverSlot()
	b, rb := acquireProverSlot()
	if a == b {
		t.Fatalf("two holders share slot %d", a)
	}
	got := make(chan int)
	go func() { c, rc := acquireProverSlot(); rc(); got <- c }()
	time.Sleep(300 * time.Millisecond)
	select {
	case c := <-got:
		t.Fatalf("a third taker got slot %d while both were held", c)
	default:
	}
	ra()
	if c := <-got; c != a {
		t.Fatalf("freed slot %d, taker got %d", a, c)
	}
	rb()
}

func TestHostMemoryIsRead(t *testing.T) {
	if m := hostMemBytes(); m < 1<<30 {
		t.Fatalf("host memory %d bytes", m)
	}
}
