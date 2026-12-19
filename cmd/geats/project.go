package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	projectManifestFile = "geats.yaml"
	maxProjectConfig    = 1 << 20
)

type projectManifest struct {
	Entry string `yaml:"entry"`
}

func runStart(args []string, stdout, stderr io.Writer) int {
	var programArgs []string
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		printStartUsage(stdout)
		return 0
	}
	if len(args) > 0 {
		if args[0] != "--" {
			printTextError(stderr, `error E0001: project arguments must follow "--"`)
			printStartUsage(stderr)
			return 2
		}
		programArgs = args[1:]
	}

	root, err := os.Getwd()
	if err != nil {
		printTextError(stderr, fmt.Sprintf("error E0001: cannot determine project directory: %v", err))
		return 1
	}
	entry, resolvedEntry, err := loadProjectEntry(root)
	if err != nil {
		printTextError(stderr, "error E0001: "+err.Error())
		return 1
	}
	source, err := os.ReadFile(resolvedEntry)
	if err != nil {
		printTextError(stderr, fmt.Sprintf("error E0001: cannot read project entry %q: %v", entry, err))
		return 1
	}
	return runSource(string(source), entry, programArgs, stderr)
}

func loadProjectEntry(root string) (string, string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", "", fmt.Errorf("cannot resolve project directory: %w", err)
	}
	manifestPath := filepath.Join(root, projectManifestFile)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("%s was not found in the current directory", projectManifestFile)
		}
		return "", "", fmt.Errorf("cannot read %s: %w", projectManifestFile, err)
	}
	if len(data) > maxProjectConfig {
		return "", "", fmt.Errorf("%s exceeds the %d-byte limit", projectManifestFile, maxProjectConfig)
	}

	var manifest projectManifest
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&manifest); err != nil {
		return "", "", fmt.Errorf("invalid %s: %w", projectManifestFile, err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return "", "", fmt.Errorf("%s must contain exactly one YAML document", projectManifestFile)
		}
		return "", "", fmt.Errorf("invalid %s: %w", projectManifestFile, err)
	}
	if manifest.Entry == "" {
		return "", "", fmt.Errorf("%s must define a non-empty entry", projectManifestFile)
	}
	if filepath.IsAbs(filepath.FromSlash(manifest.Entry)) {
		return "", "", fmt.Errorf("entry in %s must be relative to the project directory", projectManifestFile)
	}

	relativeEntry := filepath.Clean(filepath.FromSlash(manifest.Entry))
	entry := filepath.Join(root, relativeEntry)
	if !pathIsWithin(root, entry) {
		return "", "", fmt.Errorf("entry in %s must stay inside the project directory", projectManifestFile)
	}
	if filepath.Ext(entry) != ".gts" {
		return "", "", fmt.Errorf("entry in %s must use the .gts extension", projectManifestFile)
	}

	projectRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", fmt.Errorf("cannot resolve project directory: %w", err)
	}
	resolvedEntry, err := filepath.EvalSymlinks(entry)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("project entry %q was not found", manifest.Entry)
		}
		return "", "", fmt.Errorf("cannot resolve project entry %q: %w", manifest.Entry, err)
	}
	if !pathIsWithin(projectRoot, resolvedEntry) {
		return "", "", fmt.Errorf("entry in %s must stay inside the project directory", projectManifestFile)
	}
	info, err := os.Stat(resolvedEntry)
	if err != nil {
		return "", "", fmt.Errorf("cannot inspect project entry %q: %w", manifest.Entry, err)
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("project entry %q must be a regular file", manifest.Entry)
	}
	return relativeEntry, resolvedEntry, nil
}

func pathIsWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return relative != ".." &&
		!filepath.IsAbs(relative) &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func printStartUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: geats start [-- args...]")
	fmt.Fprintln(w, "Runs the entry in geats.yaml from the current directory.")
	fmt.Fprintln(w, "Project arguments must follow --.")
}
