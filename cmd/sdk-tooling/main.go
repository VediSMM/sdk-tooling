package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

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
	var actual manifest.Manifest
	if err := json.Unmarshal(encoded, &actual); err != nil {
		fmt.Fprintf(stderr, "decode manifest: %v\n", err)
		return validationFailure
	}
	if err := manifest.Verify(expected, actual); err != nil {
		fmt.Fprintf(stderr, "verify manifest: %v\n", err)
		return validationFailure
	}

	return 0
}

func writeAtomic(path string, data []byte) error {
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
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}

	return nil
}

func printRootUsage(output io.Writer) {
	fmt.Fprintln(output, "usage: sdk-tooling <manifest|verify> [options]")
}

func printManifestUsage(output io.Writer) {
	fmt.Fprintln(output, "usage: sdk-tooling manifest --contract CONTRACT_PATH --output MANIFEST_PATH")
}

func printVerifyUsage(output io.Writer) {
	fmt.Fprintln(output, "usage: sdk-tooling verify --contract CONTRACT_PATH --manifest MANIFEST_PATH")
}
