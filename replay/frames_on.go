//go:build frames

package main

import "github.com/gnolang/gno/gnovm/pkg/gnolang"

func installFrameTrace(sink func(hop)) error {
	gnolang.FrameTrace = func(_ *gnolang.Machine, h gnolang.FrameHop) { sink(hop(h)) }
	return nil
}
