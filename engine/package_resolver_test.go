package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectModuleResolverLoadsPackageAndNestedImports(t *testing.T) {
	root := t.TempDir()
	resultPath := filepath.Join(root, "result.txt")
	writePackageFile(t, root, "greeter", "manifest.toml", `
name = "greeter"
version = "1.2.0"
description = "greeting helpers"
entry = "src/main.gts"
`)
	writePackageFile(t, root, "greeter", "src/main.gts", `
import { suffix } from "./text/suffix";
export function greet(name) {
    return "halo " + name + suffix();
}
`)
	writePackageFile(t, root, "greeter", "src/text/suffix.gts", `
export function suffix() {
    return " from package";
}
`)
	source := fmt.Sprintf(`
import std from "std:fs";
import { greet as sayHello } from "greeter";
import package from "greeter";
std.fs.writeFile(%q, sayHello("geats") + " | " + package.greet("modules"));
`, resultPath)

	resolver := ProjectModuleResolver{RootDir: root}
	if err := RunWithResolver(source, filepath.Join(root, "main.gts"), resolver); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "halo geats from package | halo modules from package" {
		t.Fatalf("unexpected package output: %q", got)
	}
}

func TestRunWithArgsFindsPackagesFromWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	resultPath := filepath.Join(root, "result.txt")
	writePackageFile(t, root, "sample", "manifest.toml", `
name = "sample"
entry = "main.gts"
`)
	writePackageFile(t, root, "sample", "main.gts", `export function value() { return "loaded"; }`)

	previousWorkingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(previousWorkingDirectory); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	}()

	source := fmt.Sprintf(`
import { value } from "sample";
import std from "std:fs";
std.fs.writeFile(%q, value());
`, resultPath)
	if err := RunWithArgs(source, "main.gts", nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "loaded" {
		t.Fatalf("unexpected package output: %q", got)
	}
}

func TestProjectModuleResolverValidatesPackageManifest(t *testing.T) {
	tests := []struct {
		name        string
		manifest    string
		wantMessage string
	}{
		{
			name:        "missing manifest",
			wantMessage: "gagal membaca manifest",
		},
		{
			name:        "missing package name",
			manifest:    `entry = "main.gts"`,
			wantMessage: "wajib memiliki field name",
		},
		{
			name:        "name mismatch",
			manifest:    `name = "different"` + "\nentry = \"main.gts\"",
			wantMessage: "tidak cocok dengan specifier",
		},
		{
			name:        "missing entry",
			manifest:    `name = "sample"`,
			wantMessage: "wajib memiliki field entry",
		},
		{
			name:        "entry escapes package",
			manifest:    `name = "sample"` + "\nentry = \"../outside.gts\"",
			wantMessage: "tidak boleh keluar dari folder package",
		},
		{
			name:        "invalid entry extension",
			manifest:    `name = "sample"` + "\nentry = \"main.txt\"",
			wantMessage: "harus menggunakan ekstensi .gts",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			packageDir := filepath.Join(root, ".geats_modules", "sample")
			if err := os.MkdirAll(packageDir, 0700); err != nil {
				t.Fatal(err)
			}
			if test.manifest != "" {
				if err := os.WriteFile(filepath.Join(packageDir, "manifest.toml"), []byte(test.manifest), 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := (ProjectModuleResolver{RootDir: root}).Resolve("main.gts", "sample")
			if err == nil || !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("got error %v, want substring %q", err, test.wantMessage)
			}
		})
	}
}

func TestProjectModuleResolverRejectsInvalidPackageSpecifier(t *testing.T) {
	for _, specifier := range []string{"", "foo/../outside", `foo\bar`, "std:unknown"} {
		_, err := (ProjectModuleResolver{RootDir: t.TempDir()}).Resolve("main.gts", specifier)
		if err == nil {
			t.Errorf("expected specifier %q to be rejected", specifier)
		}
	}
}

func writePackageFile(t *testing.T, root, packageName, relativePath, content string) {
	t.Helper()
	path := filepath.Join(root, ".geats_modules", filepath.FromSlash(packageName), filepath.FromSlash(relativePath))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
