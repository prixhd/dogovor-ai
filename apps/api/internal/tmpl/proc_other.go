//go:build !unix

package tmpl

import "os/exec"

// killTree: process groups are a Unix feature; elsewhere only the direct
// process is killed (WaitDelay still bounds the wait).
func killTree(*exec.Cmd) {}
