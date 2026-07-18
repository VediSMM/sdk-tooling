//go:build !aix && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !zos

package fixtures

import (
	"fmt"
	"os"
	"runtime"
)

func openDirectoryNoFollow(_ string) (*os.File, error) {
	return nil, fmt.Errorf("secure descriptor-relative no-follow open is unsupported on %s", runtime.GOOS)
}

func openFileAtNoFollow(_ *os.File, _ string) (*os.File, error) {
	return nil, fmt.Errorf("secure descriptor-relative no-follow open is unsupported on %s", runtime.GOOS)
}
