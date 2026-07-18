package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func TestManifestCommandAtomicallyReplacesOutputWithMode0644(t *testing.T) {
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
	if got := info.Mode().Perm(); got != 0o644 {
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
		{name: "future fixtures command", args: []string{"fixtures", "--directory", directory}, want: 2},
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
