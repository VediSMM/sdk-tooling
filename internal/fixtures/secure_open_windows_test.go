//go:build windows

package fixtures

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsRegenerateCreatesVerifiableIndex(t *testing.T) {
	directory := copyCanonicalFixtures(t)
	if err := Regenerate(directory); err != nil {
		t.Fatalf("Regenerate: %v", err)
	}
	if err := Verify(directory); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	assertNoIndexTemporaryArtifacts(t, directory)
}

func TestWindowsSecureOpenRejectsFileSymlinkWhenPermitted(t *testing.T) {
	directoryPath := t.TempDir()
	target := filepath.Join(t.TempDir(), "target.json")
	writeFixture(t, filepath.Dir(target), filepath.Base(target), []byte("{}\n"))
	if err := os.Symlink(target, filepath.Join(directoryPath, "linked.json")); err != nil {
		t.Skipf("Windows symlink creation is not permitted in this environment: %v", err)
	}

	directory, err := openSecureDirectory(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	_, _, err = directory.readFile("linked.json")
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "reparse") {
		t.Fatalf("readFile error = %q, want reparse-point rejection", err)
	}
}
