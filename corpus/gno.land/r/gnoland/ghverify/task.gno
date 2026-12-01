package ghverify

// Verbatim from gno.land/r/gnoland/ghverify (task.gno) but for `// @` lines.
// The task is written for the oracle and never read back in-realm.

import (
	"bufio"
	"bytes"
)

type verificationTask struct {
	gnoAddress   string
	githubHandle string
}

// MarshalJSON marshals the task contents to JSON.
// @ ensures result1 == nil && len(result0) > 0
func (t *verificationTask) MarshalJSON() ([]byte, error) {
	buf := new(bytes.Buffer)
	w := bufio.NewWriter(buf)

	w.Write(
		[]byte(`{"gno_address":"` + t.gnoAddress + `","github_handle":"` + t.githubHandle + `"}`),
	)

	w.Flush()
	return buf.Bytes(), nil
}
