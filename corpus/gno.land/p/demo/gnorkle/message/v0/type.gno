// Verbatim from gno.land/p/demo/gnorkle/message/v0 (type.gno) but for
// `// @` lines. The three message function types, as constants.
package message

// FuncType is the type of function that is being called by the agent.
type FuncType string

const (
	// FuncTypeIngest means the agent is sending data for ingestion.
	FuncTypeIngest FuncType = "ingest"
	// FuncTypeCommit means the agent is requesting a feed commit the transitive data
	// being held by its ingester.
	FuncTypeCommit FuncType = "commit"
	// FuncTypeRequest means the agent is requesting feed definitions for all those
	// that it is whitelisted to provide data for.
	FuncTypeRequest FuncType = "request"
)
