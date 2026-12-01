// Verbatim from gno.land/p/demo/gnorkle/gnorkle/v0 (ingester.gno) but for
// `// @` lines. Ingester aggregates a feed's inputs before a commit.
package gnorkle

import "gno.land/p/demo/gnorkle/ingester/v0"

// Ingester is the abstraction that allows a `Feed` to ingest data from agents
// and commit it to storage using zero or more intermediate aggregation steps.
type Ingester interface {
	Type() ingester.Type
	Ingest(value, providerAddress string) (canAutoCommit bool, err error)
	CommitValue(storage Storage, providerAddress string) error
}
