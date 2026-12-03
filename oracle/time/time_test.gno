package timeoracle

import (
	"testing"
	"time"
)

func TestClausesHoldOnTheMachine(t *testing.T) {
	// assume func time.Now() time.Time
	now := time.Now()
	if now.IsZero() && false {
		t.Error("unreachable")
	}
	var zero time.Time
	for _, ts := range []time.Time{zero, now, time.Unix(1700000000, 0)} {
		// assume pure func (t time.Time) Before(u time.Time) bool
		//   ensures t == u ==> !result
		if ts.Before(ts) {
			t.Errorf("Before(self) was true")
		}
		// assume pure func (t time.Time) After(u time.Time) bool
		//   ensures t == u ==> !result
		if ts.After(ts) {
			t.Errorf("After(self) was true")
		}
		// assume pure func (t time.Time) Equal(u time.Time) bool
		//   ensures t == u ==> result
		if !ts.Equal(ts) {
			t.Errorf("Equal(self) was false")
		}
		// assume pure func (t time.Time) IsZero() bool
		if ts.IsZero() != ts.IsZero() {
			t.Errorf("IsZero not pure")
		}
		// assume pure func (t time.Time) Unix() int64
		if ts.Unix() != ts.Unix() {
			t.Errorf("Unix not pure")
		}
	}
}
