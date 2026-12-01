package qq

// I exposes qq's anonymous interface: m is unexported in qq, so a nil *I is a
// different dynamic type from another package's nil *interface{ m() }.
type I = interface{ m() }

// E is the exported-method twin of I: M is bare in every package, so a nil
// *E is the same dynamic type as any package's nil *interface{ M() }.
type E = interface{ M() }
