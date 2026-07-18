//go:build !windows && !aix && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris && !zos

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

func createFileAtNoFollow(_ *os.File, _ string, _ os.FileMode) (*os.File, error) {
	return nil, fmt.Errorf("secure descriptor-relative no-follow create is unsupported on %s", runtime.GOOS)
}

func renameFileAt(_, _ *os.File, _, _ string) error {
	return fmt.Errorf("secure descriptor-relative rename is unsupported on %s", runtime.GOOS)
}

func removeFileAt(_ *os.File, _ string) error {
	return fmt.Errorf("secure descriptor-relative removal is unsupported on %s", runtime.GOOS)
}
