package ifinitaddr

// The struct target of a multi-value define has its address taken, so it is
// built as a heap object from the call's result; the p/lou/blog shape.
type stamp struct {
	sec  int
	nsec int
}

func parse(s string) (stamp, error) {
	return stamp{sec: len(s)}, nil
}

func tryParse(formats []string) *stamp {
	for _, f := range formats {
		if t, err := parse(f); err == nil {
			return &t
		}
	}
	return nil
}

// Refused: assigning with = into an addressed struct.
func reparse(s string) *stamp {
	var t stamp
	p := &t
	var err error
	t, err = parse(s)
	if err != nil {
		return nil
	}
	return p
}
