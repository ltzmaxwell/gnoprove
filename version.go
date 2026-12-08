package main

import "runtime/debug"

// Version is the version this binary reports on -version and records
// in every certificate's prover entry. Overridden at release build time via
// `-ldflags "-X main.Version=vX.Y.Z"`; otherwise filled from Go module/VCS
// build info when available.
var Version = "v0.6.0-dev"

func init() {
	if Version != "v0.6.0-dev" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		Version = v
		return
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if len(rev) >= 7 {
		v := "v0.6.0-dev+" + rev[:7]
		if dirty {
			v += "-dirty"
		}
		Version = v
	}
}
