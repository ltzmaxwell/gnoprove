package typenamedlocal

// A range variable whose address is taken lives in a cell, fresh each
// iteration; naming it like its type is the shape p/demo/releases has.
type release struct {
	version string
	notes   string
}

type changelog struct {
	releases []release
}

func (c *changelog) ByVersion(version string) *release {
	for _, release := range c.releases {
		if release.version == version {
			return &release
		}
	}
	return nil
}

// A scalar range value, and a map key, addressed the same way.
func lastPtr(xs []int) *int {
	var p *int
	for _, x := range xs {
		p = &x
	}
	return p
}

func anyKey(m map[string]int) *string {
	for k := range m {
		return &k
	}
	return nil
}

// The inner addressed struct `release` and the outer `*release` local are
// alpha-renamed apart (`release`/`release_c` vs `release_s`) so both scopes
// translate cleanly without colliding on the cell name.
func (c *changelog) Render(path string) string {
	if path == "" {
		for _, release := range c.releases {
			p := &release
			return p.notes
		}
		return ""
	}
	release := c.ByVersion(path)
	if release != nil {
		return release.notes
	}
	return "no such release"
}
