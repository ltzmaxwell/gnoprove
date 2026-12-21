//go:build !unix

package main

// Without file locks every process gets slot 0: provers are not bounded.
func tryLockFile(path string) (func(), bool) { return func() {}, true }
