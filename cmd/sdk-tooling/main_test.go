package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/VediSMM/sdk-tooling/internal/fixtures"
)

func TestManifestCommandWritesTrailingNewline(t *testing.T) {
	output := filepath.Join(t.TempDir(), "manifest.json")
	var stdout, stderr bytes.Buffer

	exitCode := run([]string{
		"manifest",
		"--contract", filepath.Join("..", "..", "testdata", "minimal-openapi.json"),
		"--output", output,
	}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run exit code = %d, stderr = %q", exitCode, stderr.String())
	}

	encoded, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(encoded, []byte("\n")) || bytes.HasSuffix(encoded, []byte("\n\n")) {
		t.Fatalf("manifest trailing newlines are incorrect: %q", encoded)
	}
}

func TestManifestCommandPreservesExistingOutputOnFailure(t *testing.T) {
	directory := t.TempDir()
	contract := filepath.Join(directory, "invalid-openapi.json")
	if err := os.WriteFile(contract, []byte(`{"openapi":"3.0.3"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(directory, "manifest.json")
	want := []byte("existing manifest must survive\n")
	if err := os.WriteFile(output, want, 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	exitCode := run([]string{
		"manifest",
		"--contract", contract,
		"--output", output,
	}, &stdout, &stderr)
	if exitCode != 1 {
		t.Fatalf("run exit code = %d, want validation failure 1; stderr = %q", exitCode, stderr.String())
	}

	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("existing output changed after failure: got %q, want %q", got, want)
	}
}

func TestManifestCommandAtomicallyReplacesOutput(t *testing.T) {
	output := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(output, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	exitCode := run([]string{
		"manifest",
		"--contract", filepath.Join("..", "..", "testdata", "minimal-openapi.json"),
		"--output", output,
	}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("run exit code = %d, stderr = %q", exitCode, stderr.String())
	}

	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); runtime.GOOS != "windows" && got != 0o644 {
		t.Fatalf("output mode = %04o, want 0644", got)
	}
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(output), ".manifest.json.tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files remain after success: %v", matches)
	}
}

func TestWriteAtomicPreservesDestinationWhenRenameFails(t *testing.T) {
	directory := t.TempDir()
	destination := filepath.Join(directory, "manifest.json")
	want := []byte("existing manifest\n")
	if err := os.WriteFile(destination, want, 0o600); err != nil {
		t.Fatal(err)
	}

	renameFailure := errors.New("injected rename failure")
	renameCalled := false
	err := writeAtomicWithRename(destination, []byte("replacement manifest\n"), func(source, target string) error {
		renameCalled = true
		if target != destination {
			t.Errorf("rename target = %q, want %q", target, destination)
		}
		if got, readErr := os.ReadFile(source); readErr != nil {
			t.Errorf("read temporary source: %v", readErr)
		} else if string(got) != "replacement manifest\n" {
			t.Errorf("temporary source = %q, want replacement bytes", got)
		}
		return renameFailure
	})
	if !errors.Is(err, renameFailure) {
		t.Fatalf("writeAtomicWithRename error = %v, want injected rename failure", err)
	}
	if !renameCalled {
		t.Fatal("writeAtomicWithRename did not reach rename after creating the temporary file")
	}
	got, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("existing destination changed: got %q, want %q", got, want)
	}
	matches, err := filepath.Glob(filepath.Join(directory, ".manifest.json.tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files remain after rename failure: %v", matches)
	}
}

func TestVerifyCommandAcceptsGeneratedManifest(t *testing.T) {
	output := filepath.Join(t.TempDir(), "manifest.json")
	contract := filepath.Join("..", "..", "testdata", "minimal-openapi.json")
	var stdout, stderr bytes.Buffer
	if exitCode := run([]string{
		"manifest", "--contract", contract, "--output", output,
	}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("manifest exit code = %d, stderr = %q", exitCode, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if exitCode := run([]string{
		"verify", "--contract", contract, "--manifest", output,
	}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("verify exit code = %d, stderr = %q", exitCode, stderr.String())
	}
}

func TestCLIExitClassification(t *testing.T) {
	directory := t.TempDir()
	invalidContract := filepath.Join(directory, "invalid.json")
	if err := os.WriteFile(invalidContract, []byte(`not JSON`), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		args []string
		want int
	}{
		{name: "no command", args: nil, want: 2},
		{name: "unknown command", args: []string{"unknown"}, want: 2},
		{name: "missing fixtures directory", args: []string{"fixtures"}, want: 2},
		{name: "missing manifest output", args: []string{"manifest", "--contract", invalidContract}, want: 2},
		{name: "unexpected manifest argument", args: []string{"manifest", "extra"}, want: 2},
		{name: "invalid contract", args: []string{"manifest", "--contract", invalidContract, "--output", filepath.Join(directory, "output.json")}, want: 1},
		{name: "missing stored manifest", args: []string{"verify", "--contract", filepath.Join("..", "..", "testdata", "minimal-openapi.json"), "--manifest", filepath.Join(directory, "missing.json")}, want: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(test.args, &stdout, &stderr)
			if got != test.want {
				t.Fatalf("run exit code = %d, want %d; stderr = %q", got, test.want, stderr.String())
			}
			if stderr.Len() == 0 {
				t.Fatal("run did not print an error to stderr")
			}
		})
	}
}

func TestFixturesCommandWritesIndexWithoutChangingSourceFixtures(t *testing.T) {
	directory := copyFixtureDirectory(t)
	before := readFixtureFiles(t, directory)
	var stdout, stderr bytes.Buffer
	generatedIndexes := make([][]byte, 0, 2)

	for generation := 1; generation <= 2; generation++ {
		stdout.Reset()
		stderr.Reset()
		exitCode := run([]string{"fixtures", "--directory", directory}, &stdout, &stderr)
		if exitCode != 0 {
			t.Fatalf("fixtures generation %d exit code = %d, stderr = %q", generation, exitCode, stderr.String())
		}
		if err := fixtures.Verify(directory); err != nil {
			t.Fatalf("Verify generated fixture index after generation %d: %v", generation, err)
		}
		indexBytes, err := os.ReadFile(filepath.Join(directory, "index.json"))
		if err != nil {
			t.Fatal(err)
		}
		generatedIndexes = append(generatedIndexes, indexBytes)
		matches, err := filepath.Glob(filepath.Join(directory, ".index.json.tmp-*"))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Fatalf("temporary index artifacts remain after generation %d: %v", generation, matches)
		}

		after := readFixtureFiles(t, directory)
		if len(after) != len(before) {
			t.Fatalf("fixture count changed after generation %d: got %d, want %d", generation, len(after), len(before))
		}
		for name, want := range before {
			if got := after[name]; !bytes.Equal(got, want) {
				t.Fatalf("fixture %q changed after generation %d: got %q, want %q", name, generation, got, want)
			}
		}
	}
	if !bytes.Equal(generatedIndexes[0], generatedIndexes[1]) {
		t.Fatalf("fixture index is not deterministic:\nfirst:  %q\nsecond: %q", generatedIndexes[0], generatedIndexes[1])
	}
}

func TestFixturesCommandClassifiesValidationFailureAsExitOne(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "unsafe.json"), []byte(`{"password":"unsafe"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	exitCode := run([]string{"fixtures", "--directory", directory}, &stdout, &stderr)
	if exitCode != 1 {
		t.Fatalf("fixtures exit code = %d, want validation failure 1; stderr = %q", exitCode, stderr.String())
	}
	if !strings.Contains(stderr.String(), "password") {
		t.Fatalf("fixtures stderr = %q, want password validation error", stderr.String())
	}
}

func TestFixturesCommandPreservesIndexOnValidationFailure(t *testing.T) {
	directory := t.TempDir()
	want := []byte("existing index must survive\n")
	if err := os.WriteFile(filepath.Join(directory, "index.json"), want, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "unsafe.json"), []byte(`{"authorization":"unsafe"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	exitCode := run([]string{"fixtures", "--directory", directory}, &stdout, &stderr)
	if exitCode != 1 {
		t.Fatalf("fixtures exit code = %d, want validation failure 1; stderr = %q", exitCode, stderr.String())
	}
	got, err := os.ReadFile(filepath.Join(directory, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("existing index changed after validation failure: got %q, want %q", got, want)
	}
}

func copyFixtureDirectory(t *testing.T) string {
	t.Helper()
	source := filepath.Join("..", "..", "fixtures")
	destination := t.TempDir()
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "index.json" {
			continue
		}
		encoded, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(destination, entry.Name()), encoded, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return destination
}

func readFixtureFiles(t *testing.T, directory string) map[string][]byte {
	t.Helper()
	result := make(map[string][]byte)
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "index.json" || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		encoded, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		result[entry.Name()] = encoded
	}
	return result
}

func TestVerifyCommandClassifiesDriftAsExitOne(t *testing.T) {
	directory := t.TempDir()
	contract := filepath.Join(directory, "contract.json")
	raw := []byte(`{"openapi":"3.1.0","info":{"version":"1.0.0"},"paths":{}}`)
	if err := os.WriteFile(contract, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(directory, "manifest.json")
	var stdout, stderr bytes.Buffer
	if exitCode := run([]string{
		"manifest", "--contract", contract, "--output", output,
	}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("manifest exit code = %d, stderr = %q", exitCode, stderr.String())
	}
	if err := os.WriteFile(contract, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	exitCode := run([]string{
		"verify", "--contract", contract, "--manifest", output,
	}, &stdout, &stderr)
	if exitCode != 1 {
		t.Fatalf("verify exit code = %d, want drift failure 1; stderr = %q", exitCode, stderr.String())
	}
	if !strings.Contains(stderr.String(), "contract SHA-256 mismatch") {
		t.Fatalf("verify stderr = %q, want contract SHA-256 mismatch", stderr.String())
	}
}

func TestVerifyCommandRejectsUnknownTopLevelManifestField(t *testing.T) {
	contract, storedManifest, encoded := generatedManifest(t)
	encoded = bytes.Replace(encoded, []byte("{\n"), []byte("{\n  \"unexpected\": true,\n"), 1)
	if err := os.WriteFile(storedManifest, encoded, 0o600); err != nil {
		t.Fatal(err)
	}

	assertVerifyFailure(t, contract, storedManifest, "unknown field \"unexpected\"")
}

func TestVerifyCommandRejectsUnknownNestedOperationField(t *testing.T) {
	contract, storedManifest, encoded := generatedManifest(t)
	needle := []byte("    {\n      \"operation_id\"")
	replacement := []byte("    {\n      \"unexpected\": true,\n      \"operation_id\"")
	if !bytes.Contains(encoded, needle) {
		t.Fatal("generated manifest did not contain an operation object")
	}
	encoded = bytes.Replace(encoded, needle, replacement, 1)
	if err := os.WriteFile(storedManifest, encoded, 0o600); err != nil {
		t.Fatal(err)
	}

	assertVerifyFailure(t, contract, storedManifest, "unknown field \"unexpected\"")
}

func TestVerifyCommandRejectsSecondJSONValue(t *testing.T) {
	contract, storedManifest, encoded := generatedManifest(t)
	encoded = append(encoded, []byte("{}\n")...)
	if err := os.WriteFile(storedManifest, encoded, 0o600); err != nil {
		t.Fatal(err)
	}

	assertVerifyFailure(t, contract, storedManifest, "decode manifest")
}

func generatedManifest(t *testing.T) (string, string, []byte) {
	t.Helper()
	contract := filepath.Join("..", "..", "testdata", "minimal-openapi.json")
	storedManifest := filepath.Join(t.TempDir(), "manifest.json")
	var stdout, stderr bytes.Buffer
	if exitCode := run([]string{
		"manifest", "--contract", contract, "--output", storedManifest,
	}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("manifest exit code = %d, stderr = %q", exitCode, stderr.String())
	}
	encoded, err := os.ReadFile(storedManifest)
	if err != nil {
		t.Fatal(err)
	}
	return contract, storedManifest, encoded
}

func assertVerifyFailure(t *testing.T, contract, storedManifest, message string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{
		"verify", "--contract", contract, "--manifest", storedManifest,
	}, &stdout, &stderr)
	if exitCode != 1 {
		t.Fatalf("verify exit code = %d, want contract/drift failure 1; stderr = %q", exitCode, stderr.String())
	}
	if !strings.Contains(stderr.String(), message) {
		t.Fatalf("verify stderr = %q, want %q", stderr.String(), message)
	}
}
