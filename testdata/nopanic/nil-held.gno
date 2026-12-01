package main

type C struct{ n int }

// @ nopanic
func (c *C) Inc() { c.n++ }

func main() {
	c := &C{}
	c.Inc()
	println(c.n)
}
