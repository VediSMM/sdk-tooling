package fixtures

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegenerateRemainsAnchoredWhenDirectoryPathIsReplaced(t *testing.T) {
	directoryPath := copyCanonicalFixtures(t)
	fixturePath := filepath.Join(directoryPath, "pagination.json")
	fixtureBytes, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixturePath, append(fixtureBytes, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	oldIndex, err := os.ReadFile(filepath.Join(directoryPath, "index.json"))
	if err != nil {
		t.Fatal(err)
	}

	movedPath := directoryPath + "-moved"
	err = regenerateWithHooks(directoryPath, regenerateHooks{
		beforeWrite: func() error {
			if err := os.Rename(directoryPath, movedPath); err != nil {
				return err
			}
			return os.Mkdir(directoryPath, 0o700)
		},
	})
	if err != nil {
		t.Fatalf("regenerateWithHooks: %v", err)
	}
	if _, err := os.Stat(filepath.Join(directoryPath, "index.json")); !os.IsNotExist(err) {
		t.Fatalf("replacement path received index.json: %v", err)
	}
	newIndex, err := os.ReadFile(filepath.Join(movedPath, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(newIndex, oldIndex) {
		t.Fatal("anchored directory retained the stale index bytes")
	}
	if err := Verify(movedPath); err != nil {
		t.Fatalf("Verify anchored directory after regeneration: %v", err)
	}
	assertNoIndexTemporaryArtifacts(t, movedPath)
	assertNoIndexTemporaryArtifacts(t, directoryPath)
}

func TestRegeneratePreservesIndexAndCleansTempWhenRenameFails(t *testing.T) {
	directoryPath := copyCanonicalFixtures(t)
	want, err := os.ReadFile(filepath.Join(directoryPath, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	fixturePath := filepath.Join(directoryPath, "pagination.json")
	fixtureBytes, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixturePath, append(fixtureBytes, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	renameFailure := errors.New("injected rename failure")

	err = regenerateWithHooks(directoryPath, regenerateHooks{
		rename: func(*secureDirectory, *os.File, string, string) error {
			return renameFailure
		},
	})
	if !errors.Is(err, renameFailure) {
		t.Fatalf("regenerateWithHooks error = %v, want injected rename failure", err)
	}
	got, err := os.ReadFile(filepath.Join(directoryPath, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("existing index changed after rename failure: got %q, want %q", got, want)
	}
	assertNoIndexTemporaryArtifacts(t, directoryPath)
}

func assertNoIndexTemporaryArtifacts(t *testing.T, directory string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".index.json.tmp-") {
			t.Fatalf("temporary index artifact remains: %s", entry.Name())
		}
	}
}
