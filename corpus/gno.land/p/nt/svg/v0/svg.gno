package svg
// Verbatim from gno.land/p/nt/svg/v0 (doc.gno, svg.gno) but for `// @` lines.
// Markup text is uninterpreted (ufmt, base64), so those clauses are honest
// but not discharged by the model.


import (
	"encoding/base64"
	"strings"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/ufmt/v0"
)

type Canvas struct {
	Width, Height int
	ViewBox       string
	Elems         []Elem
	Style         *avl.Tree
}

type Elem interface{ String() string }

// @ ensures result != nil && result.Width == width && result.Height == height && result.Style == nil
func NewCanvas(width, height int) *Canvas {
	return &Canvas{
		Width:  width,
		Height: height,
		Style:  nil,
	}
}

// @ requires c.Style == nil || owns(c.Style)
// @ ensures owns(c.Style) && result == c
func (c *Canvas) AddStyle(key, value string) *Canvas {
	if c.Style == nil {
		c.Style = avl.NewTree()
	}
	c.Style.Set(key, value)
	return c
}

// @ requires owns(c.ViewBox)
// @ ensures owns(c.ViewBox) && result == c
func (c *Canvas) WithViewBox(x, y, width, height int) *Canvas {
	c.ViewBox = ufmt.Sprintf("%d %d %d %d", x, y, width, height)
	return c
}

// Render renders your canvas
// @ ensures len(result) > 0
func (c Canvas) Render(alt string) string {
	base64SVG := base64.StdEncoding.EncodeToString([]byte(c.String()))
	return ufmt.Sprintf("![%s](data:image/svg+xml;base64,%s)", alt, base64SVG)
}

// @ ensures len(result) >= len("</svg>")
func (c Canvas) String() string {
	out := ""
	out += ufmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="%s">`, c.Width, c.Height, c.ViewBox)
	if c.Style != nil {
		out += "<style>"
		c.Style.Iterate("", "", func(k string, val interface{}) bool {
			v := val.(string)
			out += ufmt.Sprintf("%s{%s}", k, v)
			return false
		})
		out += "</style>"
	}
	for _, elem := range c.Elems {
		out += elem.String()
	}
	out += "</svg>"
	return out
}

// @ ensures len(result) > 0
func (c Canvas) Base64() string {
	out := c.String()
	return base64.StdEncoding.EncodeToString([]byte(out))
}

// @ requires owns(c.Elems)
// @ ensures owns(c.Elems) && len(c.Elems) == old(len(c.Elems)) + len(elem)
func (c *Canvas) Append(elem ...Elem) {
	c.Elems = append(c.Elems, elem...)
}

type BaseAttrs struct {
	ID          string
	Class       string
	Style       string
	Stroke      string
	StrokeWidth string
	Opacity     string
	Transform   string
	Visibility  string
}

// @ ensures b.ID == "" && b.Class == "" && b.Style == "" && b.Stroke == "" && b.StrokeWidth == "" && b.Opacity == "" && b.Transform == "" && b.Visibility == "" ==> result == ""
func (b BaseAttrs) String() string {
	var elems []string

	if b.ID != "" {
		elems = append(elems, `id="`+b.ID+`"`)
	}
	if b.Class != "" {
		elems = append(elems, `class="`+b.Class+`"`)
	}
	if b.Style != "" {
		elems = append(elems, `style="`+b.Style+`"`)
	}
	if b.Stroke != "" {
		elems = append(elems, `stroke="`+b.Stroke+`"`)
	}
	if b.StrokeWidth != "" {
		elems = append(elems, `stroke-width="`+b.StrokeWidth+`"`)
	}
	if b.Opacity != "" {
		elems = append(elems, `opacity="`+b.Opacity+`"`)
	}
	if b.Transform != "" {
		elems = append(elems, `transform="`+b.Transform+`"`)
	}
	if b.Visibility != "" {
		elems = append(elems, `visibility="`+b.Visibility+`"`)
	}
	if len(elems) == 0 {
		return ""
	}
	return strings.Join(elems, " ")
}

type Circle struct {
	CX   int // center X
	CY   int // center Y
	R    int // radius
	Fill string
	Attr BaseAttrs
}

// @ ensures len(result) > 0
func (c Circle) String() string {
	return ufmt.Sprintf(`<circle cx="%d" cy="%d" r="%d" fill="%s" %s/>`, c.CX, c.CY, c.R, c.Fill, c.Attr.String())
}

// @ ensures result != nil && result.CX == cx && result.CY == cy && result.R == r && result.Fill == fill
func NewCircle(cx, cy, r int, fill string) *Circle {
	return &Circle{
		CX:   cx,
		CY:   cy,
		R:    r,
		Fill: fill,
	}
}

// @ requires owns(c.Attr)
// @ ensures owns(c.Attr) && result == c && c.Attr.Class == class
func (c *Circle) WithClass(class string) *Circle {
	c.Attr.Class = class
	return c
}

type Ellipse struct {
	CX   int // center X
	CY   int // center Y
	RX   int // radius X
	RY   int // radius Y
	Fill string
	Attr BaseAttrs
}

// @ ensures len(result) > 0
func (e Ellipse) String() string {
	return ufmt.Sprintf(`<ellipse cx="%d" cy="%d" rx="%d" ry="%d" fill="%s" %s/>`, e.CX, e.CY, e.RX, e.RY, e.Fill, e.Attr.String())
}

// @ ensures result != nil && result.CX == cx && result.CY == cy && result.Fill == fill
func NewEllipse(cx, cy int, fill string) *Ellipse {
	return &Ellipse{
		CX:   cx,
		CY:   cy,
		Fill: fill,
	}
}

// @ requires owns(e.Attr)
// @ ensures owns(e.Attr) && result == e && e.Attr.Class == class
func (e *Ellipse) WithClass(class string) *Ellipse {
	e.Attr.Class = class
	return e
}

type Rectangle struct {
	X, Y, Width, Height int
	RX, RY              int // corner radiuses
	Fill                string
	Attr                BaseAttrs
}

// @ ensures len(result) > 0
func (r Rectangle) String() string {
	return ufmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="%d" rx="%d" ry="%d" fill="%s" %s/>`, r.X, r.Y, r.Width, r.Height, r.RX, r.RY, r.Fill, r.Attr.String())
}

// @ ensures result != nil && result.X == x && result.Y == y && result.Width == width && result.Height == height && result.Fill == fill
func NewRectangle(x, y, width, height int, fill string) *Rectangle {
	return &Rectangle{
		X:      x,
		Y:      y,
		Width:  width,
		Height: height,
		Fill:   fill,
	}
}

// @ requires owns(r.Attr)
// @ ensures owns(r.Attr) && result == r && r.Attr.Class == class
func (r *Rectangle) WithClass(class string) *Rectangle {
	r.Attr.Class = class
	return r
}

type Path struct {
	D    string
	Fill string
	Attr BaseAttrs
}

// @ ensures len(result) > 0
func (p Path) String() string {
	return ufmt.Sprintf(`<path d="%s" fill="%s" %s/>`, p.D, p.Fill, p.Attr.String())
}

// @ ensures result != nil && result.D == d && result.Fill == fill
func NewPath(d, fill string) *Path {
	return &Path{
		D:    d,
		Fill: fill,
	}
}

// @ requires owns(p.Attr)
// @ ensures owns(p.Attr) && result == p && p.Attr.Class == class
func (p *Path) WithClass(class string) *Path {
	p.Attr.Class = class
	return p
}

type Polygon struct { // closed shape
	Points string
	Fill   string
	Attr   BaseAttrs
}

// @ ensures len(result) > 0
func (p Polygon) String() string {
	return ufmt.Sprintf(`<polygon points="%s" fill="%s" %s/>`, p.Points, p.Fill, p.Attr.String())
}

// @ ensures result != nil && result.Points == points && result.Fill == fill
func NewPolygon(points, fill string) *Polygon {
	return &Polygon{
		Points: points,
		Fill:   fill,
	}
}

// @ requires owns(p.Attr)
// @ ensures owns(p.Attr) && result == p && p.Attr.Class == class
func (p *Polygon) WithClass(class string) *Polygon {
	p.Attr.Class = class
	return p
}

type Polyline struct { // polygon but not necessarily closed
	Points string
	Fill   string
	Attr   BaseAttrs
}

// @ ensures len(result) > 0
func (p Polyline) String() string {
	return ufmt.Sprintf(`<polyline points="%s" fill="%s" %s/>`, p.Points, p.Fill, p.Attr.String())
}

// @ ensures result != nil && result.Points == points && result.Fill == fill
func NewPolyline(points, fill string) *Polyline {
	return &Polyline{
		Points: points,
		Fill:   fill,
	}
}

// @ requires owns(p.Attr)
// @ ensures owns(p.Attr) && result == p && p.Attr.Class == class
func (p *Polyline) WithClass(class string) *Polyline {
	p.Attr.Class = class
	return p
}

type Text struct {
	X, Y       int
	DX, DY     int // shift text pos horizontally/ vertically
	Rotate     string
	Text, Fill string
	Attr       BaseAttrs
}

// @ ensures len(result) > 0
func (c Text) String() string {
	return ufmt.Sprintf(`<text x="%d" y="%d" dx="%d" dy="%d" rotate="%s" fill="%s" %s>%s</text>`, c.X, c.Y, c.DX, c.DY, c.Rotate, c.Fill, c.Attr.String(), c.Text)
}

// @ ensures result != nil && result.X == x && result.Y == y && result.Text == text && result.Fill == fill
func NewText(x, y int, text, fill string) *Text {
	return &Text{
		X:    x,
		Y:    y,
		Text: text,
		Fill: fill,
	}
}

// @ requires owns(c.Attr)
// @ ensures owns(c.Attr) && result == c && c.Attr.Class == class
func (c *Text) WithClass(class string) *Text {
	c.Attr.Class = class
	return c
}

type Group struct {
	Elems []Elem
	Fill  string
	Attr  BaseAttrs
}

// @ ensures len(result) > 0
func (g Group) String() string {
	out := ""
	for _, e := range g.Elems {
		out += e.String()
	}
	return ufmt.Sprintf(`<g fill="%s" %s>%s</g>`, g.Fill, g.Attr.String(), out)
}

// @ ensures result != nil && result.Fill == fill && len(result.Elems) == 0
func NewGroup(fill string) *Group {
	return &Group{
		Fill: fill,
	}
}

// @ requires owns(g.Elems)
// @ ensures owns(g.Elems) && len(g.Elems) == old(len(g.Elems)) + len(elem)
func (g *Group) Append(elem ...Elem) {
	g.Elems = append(g.Elems, elem...)
}

// @ requires owns(g.Attr)
// @ ensures owns(g.Attr) && result == g && g.Attr.Class == class
func (g *Group) WithClass(class string) *Group {
	g.Attr.Class = class
	return g
}
