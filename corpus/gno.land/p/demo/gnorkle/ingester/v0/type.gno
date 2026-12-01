// Verbatim from gno.land/p/demo/gnorkle/ingester/v0 (type.gno) but for
// `// @` lines. Two ingester kinds, with no function to contract.
package ingester

// Type indicates an ingester type.
type Type int

const (
	// TypeSingle indicates an ingester that can only ingest a single within a given period or no period.
	TypeSingle Type = iota
	// TypeMulti indicates an ingester that can ingest multiple within a given period or no period
	TypeMulti
)
