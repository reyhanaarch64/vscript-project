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
		return ModuleSource{}, fmt.Errorf("standard module tidak ditemukan: %q", specifier)
	}
	if !validPackageSpecifier(specifier) {
		return ModuleSource{}, fmt.Errorf("specifier package tidak valid: %q", specifier)
	}

	root := r.RootDir
	if root == "" {
		root = "."
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("gagal menyelesaikan project root: %w", err)
	}
	modulesDir, err := filepath.EvalSymlinks(filepath.Join(root, ".geats_modules"))
	if err != nil {
		return ModuleSource{}, fmt.Errorf(".geats_modules tidak ditemukan di project root %q: %w", root, err)
	}
	packageDir, err := filepath.EvalSymlinks(filepath.Join(modulesDir, filepath.FromSlash(specifier)))
	if err != nil {
		return ModuleSource{}, fmt.Errorf("package %q tidak ditemukan di .geats_modules: %w", specifier, err)
	}
	if err := ensurePathWithin(modulesDir, packageDir); err != nil {
		return ModuleSource{}, fmt.Errorf("path package %q keluar dari .geats_modules", specifier)
	}

	manifestPath := filepath.Join(packageDir, "manifest.toml")
	var manifest packageManifest
	if _, err := toml.DecodeFile(manifestPath, &manifest); err != nil {
		return ModuleSource{}, fmt.Errorf("gagal membaca manifest package %q: %w", specifier, err)
	}
	if manifest.Name == "" {
		return ModuleSource{}, fmt.Errorf("manifest package %q wajib memiliki field name", specifier)
	}
	if manifest.Name != specifier {
		return ModuleSource{}, fmt.Errorf("nama package di manifest %q tidak cocok dengan specifier %q", manifest.Name, specifier)
	}
	if manifest.Entry == "" {
		return ModuleSource{}, fmt.Errorf("manifest package %q wajib memiliki field entry", specifier)
	}
	if filepath.IsAbs(manifest.Entry) {
		return ModuleSource{}, fmt.Errorf("entry package %q harus relatif terhadap folder package", specifier)
	}

	entryPath := filepath.Clean(filepath.Join(packageDir, filepath.FromSlash(manifest.Entry)))
	if err := ensurePathWithin(packageDir, entryPath); err != nil {
		return ModuleSource{}, fmt.Errorf("entry package %q tidak boleh keluar dari folder package", specifier)
	}
	if filepath.Ext(entryPath) != ".gts" {
		return ModuleSource{}, fmt.Errorf("entry package %q harus menggunakan ekstensi .gts", specifier)
	}
	entryPath, err = filepath.EvalSymlinks(entryPath)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("entry package %q tidak ditemukan: %w", specifier, err)
	}
	if err := ensurePathWithin(packageDir, entryPath); err != nil {
		return ModuleSource{}, fmt.Errorf("entry package %q tidak boleh keluar dari folder package", specifier)
	}
	source, err := os.ReadFile(entryPath)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("gagal membaca entry package %q: %w", specifier, err)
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
		return fmt.Errorf("path berada di luar root")
	}
	return nil
}
