package retag

type my int

// Three writes a my where the caller has an int.
func Three(p *int) { *(*my)(p) = 3 }
