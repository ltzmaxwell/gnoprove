//go:build !frames

package main

import "errors"

func installFrameTrace(func(hop)) error {
	return errors.New("frames: build with -tags frames and the framesvm overlay (replay/frames.sh)")
}
