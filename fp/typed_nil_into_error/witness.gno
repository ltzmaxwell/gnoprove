package typednilinto

import "errors"

type E struct{}

func (e *E) Error() string { return "e" }

// @ pure
func Failed(err error) bool { return err != nil }

// @ ensures result2 == nil ==> result == 1
// @ ensures Failed(e) == (e != nil)
func F(e *E) (int, error) {
	if e == nil {
		return 1, nil
	}
	return 0, errors.New("x")
}

// @ ensures !Failed(result)
func G() *E { return nil }
