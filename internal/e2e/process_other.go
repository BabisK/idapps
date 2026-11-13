//go:build !linux

package e2e

import "os/exec"

func configureProcessGroup(_ *exec.Cmd) {}
