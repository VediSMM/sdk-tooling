package fixtures

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type secureDirectory struct {
	file *os.File
}

func openSecureDirectory(path string) (*secureDirectory, error) {
	file, err := openDirectoryNoFollow(path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.IsDir() {
		file.Close()
		return nil, fmt.Errorf("not a directory")
	}
	return &secureDirectory{file: file}, nil
}

func (directory *secureDirectory) Close() error {
	return directory.file.Close()
}

func (directory *secureDirectory) entries() ([]os.DirEntry, error) {
	return directory.file.ReadDir(-1)
}

func (directory *secureDirectory) openFile(name string) (*os.File, os.FileInfo, error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return nil, nil, fmt.Errorf("invalid fixture file name %q", name)
	}
	file, err := openFileAtNoFollow(directory.file, name)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, info, nil
}

func (directory *secureDirectory) readFile(name string) ([]byte, os.FileInfo, error) {
	file, info, err := directory.openFile(name)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	if !info.Mode().IsRegular() {
		return nil, info, fmt.Errorf("file is not regular")
	}
	encoded, err := readBoundedFile(file, info)
	if err != nil {
		return nil, info, err
	}
	return encoded, info, nil
}

func readBoundedFile(file *os.File, info os.FileInfo) ([]byte, error) {
	if info.Size() > maxFixtureBytes {
		return nil, fmt.Errorf("file exceeds 1 MiB")
	}
	encoded, err := io.ReadAll(io.LimitReader(file, maxFixtureBytes+1))
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxFixtureBytes {
		return nil, fmt.Errorf("file exceeds 1 MiB")
	}
	return encoded, nil
}
