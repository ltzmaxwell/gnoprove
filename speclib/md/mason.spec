// Markdown link helper from gno.land/p/mason/md/v0 (variadic title).
// Every clause is restated in oracle/masonmd and run on the real GnoVM.

assume func md.Link(text string, url string, title ...string) string
