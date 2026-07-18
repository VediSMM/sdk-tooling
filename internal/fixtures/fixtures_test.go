package fixtures

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyAcceptsCanonicalFixtures(t *testing.T) {
	if err := Verify(filepath.Join("..", "..", "fixtures")); err != nil {
		t.Fatalf("Verify canonical fixtures: %v", err)
	}
}

func TestVerifyRejectsChangedFixtureBytes(t *testing.T) {
	directory := copyCanonicalFixtures(t)
	path := filepath.Join(directory, "pagination.json")
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Verify(directory); err == nil {
		t.Fatal("Verify accepted changed fixture bytes")
	}
}

func TestVerifyRejectsSecretLikeKeys(t *testing.T) {
	directory := t.TempDir()
	writeFixture(t, directory, "leak.json", []byte(`{"nested":{"AcCeSs_ToKeN":"unsafe"}}`))
	writeFixture(t, directory, "index.json", []byte("{\n  \"schema_version\": \"1.0.0\",\n  \"files\": []\n}\n"))

	err := Verify(directory)
	if err == nil {
		t.Fatal("Verify accepted a secret-like key")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "access_token") {
		t.Fatalf("Verify error = %q, want access_token", err)
	}
}

func TestBuildIndexSortsNamesAndUsesSHA256(t *testing.T) {
	directory := t.TempDir()
	a := []byte("{\"name\":\"a\"}\n")
	b := []byte("{\"name\":\"b\"}\n")
	writeFixture(t, directory, "b.json", b)
	writeFixture(t, directory, "index.json", []byte("not part of the index"))
	writeFixture(t, directory, "a.json", a)

	index, err := BuildIndex(directory)
	if err != nil {
		t.Fatalf("BuildIndex: %v", err)
	}
	if index.SchemaVersion != "1.0.0" {
		t.Fatalf("SchemaVersion = %q, want 1.0.0", index.SchemaVersion)
	}
	if len(index.Files) != 2 {
		t.Fatalf("len(Files) = %d, want 2", len(index.Files))
	}

	assertEntry(t, index.Files[0], "a.json", a)
	assertEntry(t, index.Files[1], "b.json", b)
}

func TestBuildIndexRejectsInvalidWebhookHMAC(t *testing.T) {
	directory := copyCanonicalFixtures(t)
	path := filepath.Join(directory, webhookFixtureName)
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	encoded = bytes.Replace(encoded, []byte(`"expected_hex": "a279`), []byte(`"expected_hex": "b279`), 1)
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = BuildIndex(directory)
	if err == nil {
		t.Fatal("BuildIndex accepted an invalid webhook HMAC")
	}
	if !strings.Contains(err.Error(), "computed webhook HMAC") {
		t.Fatalf("BuildIndex error = %q, want computed webhook HMAC", err)
	}
}

func TestBuildIndexRejectsSymlink(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(t.TempDir(), "target.json")
	if err := os.WriteFile(target, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(directory, "linked.json")); err != nil {
		t.Fatal(err)
	}

	_, err := BuildIndex(directory)
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("BuildIndex error = %q, want symlink rejection", err)
	}
}

func TestBuildIndexRejectsFixtureLargerThanOneMiB(t *testing.T) {
	directory := t.TempDir()
	encoded := append([]byte{'"'}, bytes.Repeat([]byte{'a'}, maxFixtureBytes)...)
	encoded = append(encoded, '"')
	writeFixture(t, directory, "large.json", encoded)

	_, err := BuildIndex(directory)
	if err == nil || !strings.Contains(err.Error(), "exceeds 1 MiB") {
		t.Fatalf("BuildIndex error = %q, want size rejection", err)
	}
}

func TestBuildIndexRejectsMalformedJSON(t *testing.T) {
	directory := t.TempDir()
	writeFixture(t, directory, "invalid.json", []byte("{\n"))

	_, err := BuildIndex(directory)
	if err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("BuildIndex error = %q, want invalid JSON rejection", err)
	}
}

func TestBuildIndexRejectsInvalidUTF8(t *testing.T) {
	directory := t.TempDir()
	encoded := []byte{'{', '"', 'v', 'a', 'l', 'u', 'e', '"', ':', '"', 0xff, '"', '}'}
	writeFixture(t, directory, "invalid-utf8.json", encoded)

	_, err := BuildIndex(directory)
	if err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("BuildIndex error = %q, want invalid UTF-8 rejection", err)
	}
}

func TestBuildIndexRejectsDuplicateObjectMembersAtEveryDepth(t *testing.T) {
	tests := []struct {
		name    string
		encoded []byte
	}{
		{name: "root", encoded: []byte(`{"id":1,"id":2}`)},
		{name: "nested object", encoded: []byte(`{"nested":{"id":1,"id":2}}`)},
		{name: "object in array", encoded: []byte(`{"items":[{"id":1,"id":2}]}`)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			writeFixture(t, directory, "duplicate.json", test.encoded)

			_, err := BuildIndex(directory)
			if err == nil || !strings.Contains(err.Error(), "duplicate object member") {
				t.Fatalf("BuildIndex error = %q, want duplicate object member rejection", err)
			}
		})
	}
}

func TestBuildIndexRejectsDuplicateMemberHidingForbiddenTestSecret(t *testing.T) {
	directory := copyCanonicalFixtures(t)
	path := filepath.Join(directory, webhookFixtureName)
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	encoded = bytes.Replace(
		encoded,
		[]byte("{\n"),
		[]byte("{\n  \"test_secret\": \"forbidden_hidden_value\",\n"),
		1,
	)
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = BuildIndex(directory)
	if err == nil || !strings.Contains(err.Error(), "duplicate object member") {
		t.Fatalf("BuildIndex error = %q, want duplicate test_secret rejection", err)
	}
}

func TestBuildIndexDoesNotTreatKeySubstringsAsSecrets(t *testing.T) {
	directory := t.TempDir()
	writeFixture(t, directory, "safe.json", []byte(`{"authorization_code":"safe","password_policy":"safe"}`))

	if _, err := BuildIndex(directory); err != nil {
		t.Fatalf("BuildIndex rejected safe key substrings: %v", err)
	}
}

func TestBuildIndexRequiresExactReservedTestSecretFieldName(t *testing.T) {
	directory := copyCanonicalFixtures(t)
	path := filepath.Join(directory, webhookFixtureName)
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	encoded = bytes.Replace(encoded, []byte(`"test_secret"`), []byte(`"TEST_SECRET"`), 1)
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = BuildIndex(directory)
	if err == nil || !strings.Contains(err.Error(), "test_secret") {
		t.Fatalf("BuildIndex error = %q, want exact test_secret field rejection", err)
	}
}

func TestVerifyRejectsNonCanonicalIndexBytes(t *testing.T) {
	directory := copyCanonicalFixtures(t)
	path := filepath.Join(directory, "index.json")
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	err = Verify(directory)
	if err == nil || !strings.Contains(err.Error(), "exact generated bytes") {
		t.Fatalf("Verify error = %q, want exact-byte rejection", err)
	}
}

func assertEntry(t *testing.T, entry Entry, name string, content []byte) {
	t.Helper()
	digest := sha256.Sum256(content)
	wantSHA256 := hex.EncodeToString(digest[:])
	if entry.Name != name || entry.SHA256 != wantSHA256 || entry.Bytes != int64(len(content)) {
		t.Fatalf("entry = %+v, want name %q, SHA-256 %q, bytes %d", entry, name, wantSHA256, len(content))
	}
}

func copyCanonicalFixtures(t *testing.T) string {
	t.Helper()
	source := filepath.Join("..", "..", "fixtures")
	destination := t.TempDir()
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		encoded, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, destination, entry.Name(), encoded)
	}
	return destination
}

func writeFixture(t *testing.T, directory, name string, content []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(directory, name), content, 0o600); err != nil {
		t.Fatal(err)
	}
}
