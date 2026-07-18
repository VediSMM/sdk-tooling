package fixtures

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSecureDirectoryRemainsAnchoredAfterPathReplacement(t *testing.T) {
	parent := t.TempDir()
	directoryPath := filepath.Join(parent, "fixtures")
	if err := os.Mkdir(directoryPath, 0o700); err != nil {
		t.Fatal(err)
	}
	original := []byte("{\"source\":\"original\"}\n")
	writeFixture(t, directoryPath, "fixture.json", original)

	directory, err := openSecureDirectory(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	movedPath := filepath.Join(parent, "moved")
	if err := os.Rename(directoryPath, movedPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(directoryPath, 0o700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, directoryPath, "fixture.json", []byte("{\"source\":\"replacement\"}\n"))

	encoded, _, err := directory.readFile("fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(encoded, original) {
		t.Fatalf("readFile bytes = %q, want anchored original %q", encoded, original)
	}
}

func TestSecureDirectoryRejectsSymlink(t *testing.T) {
	directoryPath := t.TempDir()
	target := filepath.Join(t.TempDir(), "target.json")
	writeFixture(t, filepath.Dir(target), filepath.Base(target), []byte("{}\n"))
	if err := os.Symlink(target, filepath.Join(directoryPath, "linked.json")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("Windows symlink creation is not permitted in this environment: %v", err)
		}
		t.Fatal(err)
	}

	directory, err := openSecureDirectory(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	_, _, err = directory.readFile("linked.json")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("readFile error = %q, want symlink rejection", err)
	}
}

func TestOpenSecureDirectoryRejectsSymlink(t *testing.T) {
	target := t.TempDir()
	linkedPath := filepath.Join(t.TempDir(), "linked-directory")
	if err := os.Symlink(target, linkedPath); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("Windows symlink creation is not permitted in this environment: %v", err)
		}
		t.Fatal(err)
	}

	directory, err := openSecureDirectory(linkedPath)
	if directory != nil {
		directory.Close()
	}
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("openSecureDirectory error = %q, want symlink rejection", err)
	}
}
