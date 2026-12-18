//go:build unix

package main

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// ownGroup starts cmd in a process group of its own, so killGroup reaches
// the solvers it starts: Silicon's Z3 children outlive a killed JVM.
func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { killGroup(cmd); return nil }
}

// killGroup kills cmd's whole group; a group already gone is not an error.
func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// pidAlive reports whether pid is a running warm server of ours.
func pidAlive(pid int) bool {
	if pid <= 0 || syscall.Kill(pid, 0) != nil {
		return false
	}
	out, err := exec.Command("ps", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.Contains(string(out), "WarmSilicon.java")
}

// killPidGroup kills a warm server's group (it leads its own), and only if
// pid is still that server: a stale record must not name a reused pid.
func killPidGroup(pid int) {
	if pidAlive(pid) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}
