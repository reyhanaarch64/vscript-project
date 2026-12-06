package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

type ProjectModuleResolver struct {
	RootDir string
	state   *projectResolverState
}

type packageManifest struct {
	Name        string `toml:"name"`
	Version     string `toml:"version"`
	Description string `toml:"description"`
	Entry       string `toml:"entry"`
}

func (r ProjectModuleResolver) Resolve(importerPath, specifier string) (ModuleSource, error) {
	if filepath.IsAbs(specifier) || strings.HasPrefix(specifier, "./") || strings.HasPrefix(specifier, "../") {
		return (FileModuleResolver{}).Resolve(importerPath, specifier)
	}
	if strings.HasPrefix(specifier, "std:") {
		return ModuleSource{}, fmt.Errorf("standard module %q was not found", specifier)
	}
	if !validPackageSpecifier(specifier) {
		return ModuleSource{}, fmt.Errorf("invalid package specifier: %q", specifier)
	}

	root := r.RootDir
	if root == "" {
		root = "."
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("failed to resolve project root: %w", err)
	}
	state := r.state
	if state == nil || state.root != root {
		state, err = newProjectResolverState(root)
		if err != nil {
			return ModuleSource{}, err
		}
	}
	dependency, declared, err := state.resolveDependency(importerPath, specifier)
	if err != nil {
		return ModuleSource{}, err
	}
	if declared {
		source, err := os.ReadFile(dependency.Entry)
		if err != nil {
			return ModuleSource{}, fmt.Errorf("failed to read entry for dependency %q: %w", specifier, err)
		}
		return ModuleSource{
			ID:     "git:" + specifier + "@" + dependency.Lock.Commit + ":" + dependency.Dependency.Subdir,
			Path:   dependency.Entry,
			Source: string(source),
		}, nil
	}
	modulesDir, err := filepath.EvalSymlinks(filepath.Join(root, ".geats_modules"))
	if err != nil {
		return ModuleSource{}, fmt.Errorf("package %q is not declared in %s and .geats_modules was not found in project root %q: %w",
			specifier, moduleConfigFile, root, err)
	}
	packageDir, err := filepath.EvalSymlinks(filepath.Join(modulesDir, filepath.FromSlash(specifier)))
	if err != nil {
		return ModuleSource{}, fmt.Errorf("package %q was not found in .geats_modules: %w", specifier, err)
	}
	if err := ensurePathWithin(modulesDir, packageDir); err != nil {
		return ModuleSource{}, fmt.Errorf("package path %q escapes .geats_modules", specifier)
	}

	manifestPath := filepath.Join(packageDir, "manifest.toml")
	var manifest packageManifest
	if _, err := toml.DecodeFile(manifestPath, &manifest); err != nil {
		return ModuleSource{}, fmt.Errorf("failed to read manifest for package %q: %w", specifier, err)
	}
	if manifest.Name == "" {
		return ModuleSource{}, fmt.Errorf("manifest for package %q must define a name", specifier)
	}
	if manifest.Name != specifier {
		return ModuleSource{}, fmt.Errorf("package name in manifest %q does not match import specifier %q", manifest.Name, specifier)
	}
	if manifest.Entry == "" {
		return ModuleSource{}, fmt.Errorf("manifest for package %q must define an entry", specifier)
	}
	if filepath.IsAbs(manifest.Entry) {
		return ModuleSource{}, fmt.Errorf("entry for package %q must be relative to the package directory", specifier)
	}

	entryPath := filepath.Clean(filepath.Join(packageDir, filepath.FromSlash(manifest.Entry)))
	if err := ensurePathWithin(packageDir, entryPath); err != nil {
		return ModuleSource{}, fmt.Errorf("entry for package %q must stay inside the package directory", specifier)
	}
	if filepath.Ext(entryPath) != ".gts" {
		return ModuleSource{}, fmt.Errorf("entry for package %q must use the .gts extension", specifier)
	}
	entryPath, err = filepath.EvalSymlinks(entryPath)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("entry for package %q was not found: %w", specifier, err)
	}
	if err := ensurePathWithin(packageDir, entryPath); err != nil {
		return ModuleSource{}, fmt.Errorf("entry for package %q must stay inside the package directory", specifier)
	}
	source, err := os.ReadFile(entryPath)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("failed to read entry for package %q: %w", specifier, err)
	}
	return ModuleSource{ID: entryPath, Path: entryPath, Source: string(source)}, nil
}

func validPackageSpecifier(specifier string) bool {
	if specifier == "" || filepath.IsAbs(specifier) || strings.Contains(specifier, `\`) {
		return false
	}
	parts := strings.Split(specifier, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.Contains(part, ":") {
			return false
		}
	}
	return true
}

func ensurePathWithin(root, path string) error {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path is outside the root directory")
	}
	return nil
}
