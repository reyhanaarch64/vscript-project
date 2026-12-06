package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ProjectModuleResolver struct {
	RootDir string
	state   *projectResolverState
}

type packageManifest struct {
	Name        string `yaml:"name"`
	Version     string `yaml:"version"`
	Description string `yaml:"description"`
	Entry       string `yaml:"entry"`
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

	_, entryPath, err := readPackageManifest(packageDir, specifier)
	if err != nil {
		return ModuleSource{}, err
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
