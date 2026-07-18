//go:build windows

package fixtures

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const windowsShareAll = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

type windowsFileAttributeTagInfo struct {
	FileAttributes uint32
	ReparseTag     uint32
}

type windowsFileRenameInformation struct {
	ReplaceIfExists uint32
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [1]uint16
}

func openDirectoryNoFollow(path string) (*os.File, error) {
	objectPath, err := windowsNTPath(path)
	if err != nil {
		return nil, err
	}
	handle, err := windowsOpenNoReparse(
		0,
		objectPath,
		windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES|windows.FILE_TRAVERSE|windows.SYNCHRONIZE,
		windows.FILE_OPEN,
		windows.FILE_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT,
		0,
	)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), path), nil
}

func openFileAtNoFollow(directory *os.File, name string) (*os.File, error) {
	handle, err := windowsOpenNoReparse(
		windows.Handle(directory.Fd()),
		name,
		windows.FILE_GENERIC_READ,
		windows.FILE_OPEN,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT,
		0,
	)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), name), nil
}

func createFileAtNoFollow(directory *os.File, name string, _ os.FileMode) (*os.File, error) {
	handle, err := windowsOpenNoReparse(
		windows.Handle(directory.Fd()),
		name,
		windows.FILE_GENERIC_READ|windows.FILE_GENERIC_WRITE|windows.DELETE,
		windows.FILE_CREATE,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT,
		windows.FILE_ATTRIBUTE_NORMAL,
	)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), name), nil
}

func renameFileAt(directory, file *os.File, _, newName string) error {
	newNameUTF16, err := windows.UTF16FromString(newName)
	if err != nil {
		return err
	}
	fileNameLength := (len(newNameUTF16) - 1) * 2
	var layout windowsFileRenameInformation
	bufferSize := int(unsafe.Offsetof(layout.FileName)) + fileNameLength
	buffer := make([]byte, bufferSize)
	information := (*windowsFileRenameInformation)(unsafe.Pointer(&buffer[0]))
	information.ReplaceIfExists = windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS
	information.RootDirectory = windows.Handle(directory.Fd())
	information.FileNameLength = uint32(fileNameLength)
	copy(unsafe.Slice(&information.FileName[0], fileNameLength/2), newNameUTF16[:len(newNameUTF16)-1])

	var status windows.IO_STATUS_BLOCK
	err = windows.NtSetInformationFile(
		windows.Handle(file.Fd()),
		&status,
		&buffer[0],
		uint32(len(buffer)),
		windows.FileRenameInformation,
	)
	if ntStatus, ok := err.(windows.NTStatus); ok {
		return ntStatus.Errno()
	}
	return err
}

func removeFileAt(directory *os.File, name string) error {
	handle, err := windowsOpenNoReparse(
		windows.Handle(directory.Fd()),
		name,
		windows.DELETE|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE,
		windows.FILE_OPEN,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT,
		0,
	)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)

	deleteFile := byte(1)
	var status windows.IO_STATUS_BLOCK
	err = windows.NtSetInformationFile(
		handle,
		&status,
		&deleteFile,
		1,
		windows.FileDispositionInformation,
	)
	if ntStatus, ok := err.(windows.NTStatus); ok {
		return ntStatus.Errno()
	}
	return err
}

func windowsOpenNoReparse(root windows.Handle, name string, access, disposition, options, attributes uint32) (windows.Handle, error) {
	objectName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	objectAttributes := windows.OBJECT_ATTRIBUTES{
		Length:        uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})),
		RootDirectory: root,
		ObjectName:    objectName,
		Attributes:    windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE,
	}
	var (
		handle         windows.Handle
		status         windows.IO_STATUS_BLOCK
		allocationSize int64
	)
	err = windows.NtCreateFile(
		&handle,
		access,
		&objectAttributes,
		&status,
		&allocationSize,
		attributes,
		windowsShareAll,
		disposition,
		options|windows.FILE_OPEN_REPARSE_POINT,
		0,
		0,
	)
	if err != nil {
		if windowsIsReparseError(err) {
			return 0, fmt.Errorf("reparse point or symlink %q is forbidden: %w", name, err)
		}
		if ntStatus, ok := err.(windows.NTStatus); ok {
			return 0, ntStatus.Errno()
		}
		return 0, err
	}
	if err := windowsValidateNoReparse(handle, name); err != nil {
		windows.CloseHandle(handle)
		return 0, err
	}
	return handle, nil
}

func windowsValidateNoReparse(handle windows.Handle, name string) error {
	var info windowsFileAttributeTagInfo
	err := windows.GetFileInformationByHandleEx(
		handle,
		windows.FileAttributeTagInfo,
		(*byte)(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	)
	if err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("reparse point or symlink %q is forbidden", name)
	}
	return nil
}

func windowsIsReparseError(err error) bool {
	if errors.Is(err, windows.ERROR_REPARSE_POINT_ENCOUNTERED) ||
		errors.Is(err, windows.ERROR_STOPPED_ON_SYMLINK) {
		return true
	}
	if status, ok := err.(windows.NTStatus); ok {
		return status == windows.STATUS_REPARSE_POINT_ENCOUNTERED ||
			status == windows.STATUS_STOPPED_ON_SYMLINK ||
			status.Errno() == windows.ERROR_REPARSE_POINT_ENCOUNTERED ||
			status.Errno() == windows.ERROR_STOPPED_ON_SYMLINK
	}
	return false
}

func windowsNTPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	absolute = filepath.Clean(absolute)
	switch {
	case strings.HasPrefix(absolute, `\\?\UNC\`):
		return `\??\UNC\` + strings.TrimPrefix(absolute, `\\?\UNC\`), nil
	case strings.HasPrefix(absolute, `\\?\`):
		return `\??\` + strings.TrimPrefix(absolute, `\\?\`), nil
	case strings.HasPrefix(absolute, `\\`):
		return `\??\UNC\` + strings.TrimPrefix(absolute, `\\`), nil
	default:
		return `\??\` + absolute, nil
	}
}
