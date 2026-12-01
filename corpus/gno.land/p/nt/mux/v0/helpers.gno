package mux
// Verbatim from gno.land/p/nt/mux/v0 (handler.gno, helpers.gno, request.gno,
// response.gno, router.gno, doc.gno) but for `// @` lines: the whole
// package. Handler output is opaque to the model.


// @ requires owns(res.output)
// @ ensures owns(res.output)
func defaultNotFoundHandler(res *ResponseWriter, req *Request) {
	res.Write("404")
}
