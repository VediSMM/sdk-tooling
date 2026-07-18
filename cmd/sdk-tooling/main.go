package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/VediSMM/sdk-tooling/internal/fixtures"
	"github.com/VediSMM/sdk-tooling/internal/manifest"
	"github.com/VediSMM/sdk-tooling/internal/openapi"
)

const (
	validationFailure = 1
	usageFailure      = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printRootUsage(stderr)
		return usageFailure
	}

	switch args[0] {
	case "fixtures":
		return runFixtures(args[1:], stdout, stderr)
	case "manifest":
		return runManifest(args[1:], stdout, stderr)
	case "verify":
		return runVerify(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		printRootUsage(stderr)
		return usageFailure
	}
}

func runFixtures(args []string, _ io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("fixtures", flag.ContinueOnError)
	flags.SetOutput(stderr)
	directory := flags.String("directory", "", "path to the fixture directory")
	if err := flags.Parse(args); err != nil {
		return usageFailure
	}
	if *directory == "" || flags.NArg() != 0 {
		printFixturesUsage(stderr)
		return usageFailure
	}

	index, err := fixtures.BuildIndex(*directory)
	if err != nil {
		fmt.Fprintf(stderr, "build fixture index: %v\n", err)
		return validationFailure
	}
	encoded, err := fixtures.Marshal(index)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return validationFailure
	}
	if err := writeAtomic(filepath.Join(*directory, "index.json"), encoded); err != nil {
		fmt.Fprintf(stderr, "write fixture index: %v\n", err)
		return validationFailure
	}
	if err := fixtures.Verify(*directory); err != nil {
		fmt.Fprintf(stderr, "verify fixture index: %v\n", err)
		return validationFailure
	}

	return 0
}

func runManifest(args []string, _ io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("manifest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	contractPath := flags.String("contract", "", "path to the OpenAPI contract")
	outputPath := flags.String("output", "", "path to the generated manifest")
	if err := flags.Parse(args); err != nil {
		return usageFailure
	}
	if *contractPath == "" || *outputPath == "" || flags.NArg() != 0 {
		printManifestUsage(stderr)
		return usageFailure
	}

	document, raw, err := openapi.Load(*contractPath)
	if err != nil {
		fmt.Fprintf(stderr, "load contract: %v\n", err)
		return validationFailure
	}
	value, err := manifest.Build(document, raw)
	if err != nil {
		fmt.Fprintf(stderr, "build manifest: %v\n", err)
		return validationFailure
	}
	encoded, err := manifest.Marshal(value)
	if err != nil {
		fmt.Fprintf(stderr, "%v\n", err)
		return validationFailure
	}
	if err := writeAtomic(*outputPath, encoded); err != nil {
		fmt.Fprintf(stderr, "write manifest: %v\n", err)
		return validationFailure
	}

	return 0
}

func runVerify(args []string, _ io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	contractPath := flags.String("contract", "", "path to the OpenAPI contract")
	manifestPath := flags.String("manifest", "", "path to the stored manifest")
	if err := flags.Parse(args); err != nil {
		return usageFailure
	}
	if *contractPath == "" || *manifestPath == "" || flags.NArg() != 0 {
		printVerifyUsage(stderr)
		return usageFailure
	}

	document, raw, err := openapi.Load(*contractPath)
	if err != nil {
		fmt.Fprintf(stderr, "load contract: %v\n", err)
		return validationFailure
	}
	expected, err := manifest.Build(document, raw)
	if err != nil {
		fmt.Fprintf(stderr, "build manifest: %v\n", err)
		return validationFailure
	}

	encoded, err := os.ReadFile(*manifestPath)
	if err != nil {
		fmt.Fprintf(stderr, "read manifest: %v\n", err)
		return validationFailure
	}
	actual, err := decodeManifest(encoded)
	if err != nil {
		fmt.Fprintf(stderr, "decode manifest: %v\n", err)
		return validationFailure
	}
	if err := manifest.Verify(expected, actual); err != nil {
		fmt.Fprintf(stderr, "verify manifest: %v\n", err)
		return validationFailure
	}

	return 0
}

func decodeManifest(encoded []byte) (manifest.Manifest, error) {
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()

	var value manifest.Manifest
	if err := decoder.Decode(&value); err != nil {
		return manifest.Manifest{}, err
	}

	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return manifest.Manifest{}, fmt.Errorf("manifest must contain exactly one JSON value")
		}
		return manifest.Manifest{}, fmt.Errorf("invalid trailing data: %w", err)
	}

	return value, nil
}

func writeAtomic(path string, data []byte) error {
	return writeAtomicWithRename(path, data, os.Rename)
}

func writeAtomicWithRename(path string, data []byte, rename func(string, string) error) error {
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	if err := temporary.Chmod(0o644); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := rename(temporaryPath, path); err != nil {
		return err
	}

	return nil
}

func printRootUsage(output io.Writer) {
	fmt.Fprintln(output, "usage: sdk-tooling <fixtures|manifest|verify> [options]")
}

func printFixturesUsage(output io.Writer) {
	fmt.Fprintln(output, "usage: sdk-tooling fixtures --directory FIXTURE_DIRECTORY")
}

func printManifestUsage(output io.Writer) {
	fmt.Fprintln(output, "usage: sdk-tooling manifest --contract CONTRACT_PATH --output MANIFEST_PATH")
}

func printVerifyUsage(output io.Writer) {
	fmt.Fprintln(output, "usage: sdk-tooling verify --contract CONTRACT_PATH --manifest MANIFEST_PATH")
}
