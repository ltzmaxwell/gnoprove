package mux
// Verbatim from gno.land/p/nt/mux/v0 (handler.gno, helpers.gno, request.gno,
// response.gno, router.gno, doc.gno) but for `// @` lines: the whole
// package. Handler output is opaque to the model.


// Handler stores a route pattern with one of two handler shapes.
// Fn (HandlerFunc, no rlm) is set by HandleFunc; FnRlm (HandlerFuncRlm,
// rlm-aware non-crossing) is set by HandleFuncRlm. Exactly one is set
// per route. RenderRlm dispatches FnRlm with the supplied rlm; Render
// dispatches Fn and panics if the matched route was registered with
// HandleFuncRlm (caller used the wrong dispatch method).
type Handler struct {
	Pattern string
	Fn      HandlerFunc
	FnRlm   HandlerFuncRlm
}

type HandlerFunc func(*ResponseWriter, *Request)

// HandlerFuncRlm is the rlm-aware handler shape — non-crossing
// (`_ int, rlm realm` first params) so callers thread cur as data
// for the handler to forward to downstream crossing functions.
type HandlerFuncRlm func(_ int, rlm realm, res *ResponseWriter, req *Request)

type ErrHandlerFunc func(*ResponseWriter, *Request) error

type NotFoundHandler func(*ResponseWriter, *Request)

// TODO: AutomaticIndex
