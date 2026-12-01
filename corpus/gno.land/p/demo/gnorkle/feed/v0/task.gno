// Verbatim from gno.land/p/demo/gnorkle/feed/v0 (task.gno) but for `// @`
// lines. Task's contract belongs to its implementation; the interface only
// promises that a task serialises itself.
package feed

// Task is a unit of work that can be part of a `Feed` definition. Tasks
// are executed by agents.
type Task interface {
	MarshalJSON() ([]byte, error)
}
