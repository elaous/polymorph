//go:build !unix

package conformance

import "os/exec"

func killTree(*exec.Cmd) {}
