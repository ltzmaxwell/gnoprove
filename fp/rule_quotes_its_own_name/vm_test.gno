package quotename

import "testing"

type sink struct{ got string }

func (s *sink) Take(t *T) { s.got = Look(t) }

func TestX(t *testing.T) {
	s := &sink{}
	Each(s)
	if s.got != "t" {
		t.Fatal("got", s.got)
	}
}
