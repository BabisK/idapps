//go:build !unix

package e2e

import "os"

func openCoverageReport(path string) (*os.File, error) { return os.Open(path) }
