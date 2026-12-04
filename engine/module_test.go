package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalModulesImportsExportsAndCache(t *testing.T) {
	dir := t.TempDir()
	modulePath := filepath.Join(dir, "math.gts")
	mainPath := filepath.Join(dir, "main.gts")
	resultPath := filepath.Join(dir, "result.json")

	module := `
let privateValue = 100;
export let base = 2;
export let counter = 0;
export function add(value) {
    return value + base;
}
export function next() {
    counter = counter + 1;
    return counter;
}
`
	main := fmt.Sprintf(`
	import std from "std:fs";
	import std from "std:json";
import { add as sum, next } from "./math";
import { next as nextAgain } from "./math.gts";
let result = {
    "sum": sum(5),
    "first": next(),
    "second": nextAgain()
};
std.fs.writeFile(%q, std.json.encode(result));
`, resultPath)

	if err := os.WriteFile(modulePath, []byte(module), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mainPath, []byte(main), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run(main, mainPath); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"first":1,"second":2,"sum":7}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	if err := Run(`import { add } from "./math"; let value = privateValue;`, mainPath); err == nil ||
		!strings.Contains(err.Error(), `variabel "privateValue" tidak ditemukan`) {
		t.Fatalf("private module value should not be visible to importer, got %v", err)
	}
}

func TestNestedImportsResolveFromImporterDirectory(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.gts")
	entryPath := filepath.Join(dir, "modules", "entry.gts")
	helperPath := filepath.Join(dir, "modules", "sub", "helper.gts")
	resultPath := filepath.Join(dir, "result.txt")
	for path, source := range map[string]string{
		mainPath:  fmt.Sprintf("import std from \"std:fs\"; import { message } from \"./modules/entry\"; std.fs.writeFile(%q, message);", resultPath),
		entryPath: `import { greeting } from "./sub/helper.gts"; export let message = greeting("geats");`,
		helperPath: `export function greeting(name) {
    return "halo " + name;
}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}

	if err := runModuleFile(mainPath); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "halo geats" {
		t.Fatalf("got %q", got)
	}
}

func runModuleFile(path string) error {
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return Run(string(source), path)
}

func TestModuleErrorsAreReported(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name        string
		files       map[string]string
		source      string
		wantMessage string
	}{
		{
			name:        "missing module",
			source:      `import { value } from "./missing";`,
			wantMessage: "gagal menyelesaikan module",
		},
		{
			name: "missing export",
			files: map[string]string{
				"module.gts": `let privateValue = 1;`,
			},
			source:      `import { privateValue } from "./module";`,
			wantMessage: `tidak mengekspor "privateValue"`,
		},
		{
			name: "cyclic import",
			files: map[string]string{
				"a.gts": `import { b } from "./b"; export let a = 1;`,
				"b.gts": `import { a } from "./a"; export let b = 2;`,
			},
			source:      `import { a } from "./a";`,
			wantMessage: "cyclic import terdeteksi",
		},
		{
			name:        "package specifier requires another resolver",
			source:      `import { value } from "example-package";`,
			wantMessage: "hanya path module relatif atau absolut yang didukung",
		},
		{
			name: "duplicate local import",
			files: map[string]string{
				"module.gts": `export let first = 1; export let second = 2;`,
			},
			source:      `import { first as value, second as value } from "./module";`,
			wantMessage: `nama import "value" digunakan lebih dari sekali`,
		},
		{
			name: "duplicate export",
			files: map[string]string{
				"module.gts": `export let value = 1; export let value = 2;`,
			},
			source:      `import { value } from "./module";`,
			wantMessage: `nama export "value" dideklarasikan lebih dari sekali`,
		},
		{
			name: "import collision",
			files: map[string]string{
				"module.gts": `export let value = 1;`,
			},
			source:      `let value = 2; import { value } from "./module";`,
			wantMessage: `nama import "value" sudah dideklarasikan`,
		},
		{
			name: "nested import",
			files: map[string]string{
				"module.gts": `export let value = 1;`,
			},
			source:      `if true { import { value } from "./module"; }`,
			wantMessage: "import hanya boleh berada di top-level",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testDir := filepath.Join(dir, strings.ReplaceAll(test.name, " ", "-"))
			if err := os.MkdirAll(testDir, 0700); err != nil {
				t.Fatal(err)
			}
			for name, source := range test.files {
				if err := os.WriteFile(filepath.Join(testDir, name), []byte(source), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := Run(test.source, filepath.Join(testDir, "main.gts"))
			if err == nil || !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("got error %v, want substring %q", err, test.wantMessage)
			}
		})
	}
}

func TestExportMustBeADeclarationAndTopLevel(t *testing.T) {
	for _, source := range []string{
		`export print("side effect");`,
		`if true { export let value = 1; }`,
	} {
		if err := Run(source, "invalid-export.gts"); err == nil {
			t.Errorf("expected export error for %q", source)
		}
	}
}

type mapModuleResolver map[string]ModuleSource

func (r mapModuleResolver) Resolve(_, specifier string) (ModuleSource, error) {
	module, ok := r[specifier]
	if !ok {
		return ModuleSource{}, fmt.Errorf("module tidak ditemukan: %s", specifier)
	}
	return module, nil
}

func TestRunWithCustomModuleResolver(t *testing.T) {
	resultPath := filepath.Join(t.TempDir(), "result.txt")
	resolver := mapModuleResolver{
		"std:sample": {
			ID:     "registry:sample@1.0",
			Path:   "sample.gts",
			Source: `export function value() { return 42; }`,
		},
	}
	source := fmt.Sprintf(`import std from "std:fs"; import { value } from "std:sample"; std.fs.writeFile(%q, value());`, resultPath)
	if err := RunWithResolver(source, "main.gts", resolver); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "42" {
		t.Fatalf("got %q", got)
	}
}
