package mux
// Verbatim from gno.land/p/nt/mux/v0 (handler.gno, helpers.gno, request.gno,
// response.gno, router.gno, doc.gno) but for `// @` lines: the whole
// package. Handler output is opaque to the model.


import (
	"net/url"
	"strings"
)

// Router handles the routing and rendering logic.
type Router struct {
	routes          []Handler
	NotFoundHandler NotFoundHandler
}

// NewRouter creates a new Router instance.
// @ ensures result != nil && ownsAll(result.routes)
func NewRouter() *Router {
	return &Router{
		routes:          make([]Handler, 0),
		NotFoundHandler: defaultNotFoundHandler,
	}
}

// Render renders the output for the given path using the registered route handler.
// @ requires ownsAll(r.routes) && reads(r.NotFoundHandler)
// @ ensures ownsAll(r.routes) && reads(r.NotFoundHandler)
func (r *Router) Render(reqPath string) string {
	clearPath, rawQuery, _ := strings.Cut(reqPath, "?")
	query, _ := url.ParseQuery(rawQuery)
	reqParts := strings.Split(clearPath, "/")

	for _, route := range r.routes {
		patParts := strings.Split(route.Pattern, "/")
		wildcard := false
		for _, part := range patParts {
			if part == "*" {
				wildcard = true
				break
			}
		}
		if !wildcard && len(patParts) != len(reqParts) {
			continue
		}

		match := true
		for i := 0; i < len(patParts); i++ {
			patPart := patParts[i]
			reqPart := reqParts[i]

			if patPart == "*" {
				break
			}
			if strings.HasPrefix(patPart, "{") && strings.HasSuffix(patPart, "}") {
				continue
			}
			if patPart != reqPart {
				match = false
				break
			}
		}
		if match {
			req := &Request{
				Path:        clearPath,
				RawPath:     reqPath,
				HandlerPath: route.Pattern,
				Query:       query,
			}
			res := &ResponseWriter{}
			if route.Fn == nil {
				panic("Router.Render: route " + route.Pattern + " was registered via HandleFuncRlm; use RenderRlm to dispatch")
			}
			route.Fn(res, req)
			return res.Output()
		}
	}

	// not found
	req := &Request{Path: reqPath, Query: query}
	res := &ResponseWriter{}
	r.NotFoundHandler(res, req)
	return res.Output()
}

// RenderRlm is the rlm-aware counterpart of Render. Dispatches matched
// routes registered via HandleFuncRlm with the supplied rlm; routes
// registered via the legacy HandleFunc still work — rlm is ignored.
// Use this when the router carries any rlm-aware handlers.
// @ requires ownsAll(r.routes) && reads(r.NotFoundHandler)
// @ ensures ownsAll(r.routes) && reads(r.NotFoundHandler)
func (r *Router) RenderRlm(_ int, rlm realm, reqPath string) string {
	clearPath, rawQuery, _ := strings.Cut(reqPath, "?")
	query, _ := url.ParseQuery(rawQuery)
	reqParts := strings.Split(clearPath, "/")

	for _, route := range r.routes {
		patParts := strings.Split(route.Pattern, "/")
		wildcard := false
		for _, part := range patParts {
			if part == "*" {
				wildcard = true
				break
			}
		}
		if !wildcard && len(patParts) != len(reqParts) {
			continue
		}

		match := true
		for i := 0; i < len(patParts); i++ {
			patPart := patParts[i]
			reqPart := reqParts[i]

			if patPart == "*" {
				break
			}
			if strings.HasPrefix(patPart, "{") && strings.HasSuffix(patPart, "}") {
				continue
			}
			if patPart != reqPart {
				match = false
				break
			}
		}
		if match {
			req := &Request{
				Path:        clearPath,
				RawPath:     reqPath,
				HandlerPath: route.Pattern,
				Query:       query,
			}
			res := &ResponseWriter{}
			if route.FnRlm != nil {
				route.FnRlm(0, rlm, res, req)
			} else {
				route.Fn(res, req)
			}
			return res.Output()
		}
	}

	// not found
	req := &Request{Path: reqPath, Query: query}
	res := &ResponseWriter{}
	r.NotFoundHandler(res, req)
	return res.Output()
}

// HandleFunc registers a route and its handler function.
// @ requires ownsAll(r.routes)
// @ ensures ownsAll(r.routes) && len(r.routes) == old(len(r.routes)) + 1
func (r *Router) HandleFunc(pattern string, fn HandlerFunc) {
	route := Handler{Pattern: pattern, Fn: fn}
	r.routes = append(r.routes, route)
}

// HandleFuncRlm registers a route with a rlm-aware handler. Dispatch
// must use Router.RenderRlm — calling Router.Render on a route registered
// via HandleFuncRlm panics (no rlm to supply).
// @ requires ownsAll(r.routes)
// @ ensures ownsAll(r.routes) && len(r.routes) == old(len(r.routes)) + 1
func (r *Router) HandleFuncRlm(pattern string, fn HandlerFuncRlm) {
	route := Handler{Pattern: pattern, FnRlm: fn}
	r.routes = append(r.routes, route)
}

// HandleErrFunc registers a route and its error handler function.
// @ requires ownsAll(r.routes)
// @ ensures ownsAll(r.routes) && len(r.routes) == old(len(r.routes)) + 1
func (r *Router) HandleErrFunc(pattern string, fn ErrHandlerFunc) {
	// Convert ErrHandlerFunc to regular HandlerFunc
	handler := func(res *ResponseWriter, req *Request) {
		if err := fn(res, req); err != nil {
			res.Write("Error: " + err.Error())
		}
	}

	r.HandleFunc(pattern, handler)
}

// SetNotFoundHandler sets custom message for 404 defaultNotFoundHandler.
// @ requires owns(r.NotFoundHandler)
// @ ensures owns(r.NotFoundHandler)
func (r *Router) SetNotFoundHandler(handler NotFoundHandler) {
	r.NotFoundHandler = handler
}
