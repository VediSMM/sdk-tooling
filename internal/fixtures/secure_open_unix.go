//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris || zos

package fixtures

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func openDirectoryNoFollow(path string) (*os.File, error) {
	fd, err := unix.Open(
		path,
		unix.O_RDONLY|unix.O_CLOEXEC|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_NONBLOCK,
		0,
	)
	if err != nil {
		if err == unix.ELOOP || err == unix.EMLINK || err == unix.ENOTDIR {
			return nil, fmt.Errorf("directory %q is not a directory or is a forbidden symlink: %w", path, err)
		}
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

func openFileAtNoFollow(directory *os.File, name string) (*os.File, error) {
	fd, err := unix.Openat(
		int(directory.Fd()),
		name,
		unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK,
		0,
	)
	if err != nil {
		if err == unix.ELOOP || err == unix.EMLINK {
			return nil, fmt.Errorf("symlink %q is forbidden: %w", name, err)
		}
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}
