package mux
// Verbatim from gno.land/p/nt/mux/v0 (handler.gno, helpers.gno, request.gno,
// response.gno, router.gno, doc.gno) but for `// @` lines: the whole
// package. Handler output is opaque to the model.


import "strings"

// ResponseWriter represents the response writer.
type ResponseWriter struct {
	output strings.Builder
}

// Write appends data to the response output.
// @ requires owns(rw.output)
// @ ensures owns(rw.output)
func (rw *ResponseWriter) Write(data string) {
	rw.output.WriteString(data)
}

// Output returns the final response output.
// @ requires reads(rw.output)
// @ ensures reads(rw.output)
func (rw *ResponseWriter) Output() string {
	return rw.output.String()
}

// TODO: func (rw *ResponseWriter) Header()...
