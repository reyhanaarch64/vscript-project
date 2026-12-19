package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartRunsProjectEntryWithArgsAndRelativeImports(t *testing.T) {
	binary := buildGeatsForProjectTest(t)
	root := t.TempDir()
	writeProjectTestFile(t, root, "geats.yaml", "entry: src/main.gts\n")
	writeProjectTestFile(t, root, "message.txt", "from project root")
	writeProjectTestFile(t, root, "src/message.gts", `export function format(value) { return "loaded: " + value; }`)
	writeProjectTestFile(t, root, "src/main.gts", `
import std from "std:os";
import std from "std:fs";
import { format } from "./message.gts";
let args = std.os.args();
print(args[0]);
print(args[1]);
print(format(std.fs.readFile("message.txt")));
print(__file);
`)

	stdout, stderr, code := runGeatsInDir(t, binary, root, "start", "--", "--verbose", "two words")
	if code != 0 || stderr != "" {
		t.Fatalf("geats start = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}
	if got, want := stdout, "--verbose\ntwo words\nloaded: from project root\n"+filepath.Join("src", "main.gts")+"\n"; got != want {
		t.Fatalf("geats start stdout = %q, want %q", got, want)
	}
}

func TestStartRequiresValidProjectManifestAndEntry(t *testing.T) {
	binary := buildGeatsForProjectTest(t)
	tests := []struct {
		name        string
		manifest    string
		prepare     func(t *testing.T, root string)
		wantMessage string
	}{
		{
			name:        "missing manifest",
			wantMessage: "geats.yaml was not found",
		},
		{
			name:        "invalid yaml",
			manifest:    "entry: [\n",
			wantMessage: "invalid geats.yaml",
		},
		{
			name:        "unknown field",
			manifest:    "entri: main.gts\n",
			wantMessage: "field entri not found",
		},
		{
			name:        "duplicate field",
			manifest:    "entry: main.gts\nentry: other.gts\n",
			wantMessage: "already defined",
		},
		{
			name:        "multiple yaml documents",
			manifest:    "entry: main.gts\n---\nentry: other.gts\n",
			wantMessage: "exactly one YAML document",
		},
		{
			name:        "unknown field",
			manifest:    "unknown: value\n",
			wantMessage: "field unknown not found",
		},
		{
			name:        "missing entry field",
			manifest:    "{}\n",
			wantMessage: "must define a non-empty entry",
		},
		{
			name:        "empty entry",
			manifest:    "entry: \"\"\n",
			wantMessage: "must define a non-empty entry",
		},
		{
			name:        "absolute entry",
			manifest:    "entry: /tmp/main.gts\n",
			wantMessage: "must be relative to the project directory",
		},
		{
			name:        "entry escapes project",
			manifest:    "entry: ../main.gts\n",
			wantMessage: "must stay inside the project directory",
		},
		{
			name:        "wrong extension",
			manifest:    "entry: main.txt\n",
			wantMessage: "must use the .gts extension",
		},
		{
			name:        "entry missing",
			manifest:    "entry: main.gts\n",
			wantMessage: "project entry \"main.gts\" was not found",
		},
		{
			name:     "entry is a directory",
			manifest: "entry: source.gts\n",
			prepare: func(t *testing.T, root string) {
				if err := os.Mkdir(filepath.Join(root, "source.gts"), 0700); err != nil {
					t.Fatal(err)
				}
			},
			wantMessage: "must be a regular file",
		},
		{
			name:     "entry symlink escapes project",
			manifest: "entry: main.gts\n",
			prepare: func(t *testing.T, root string) {
				t.Helper()
				outside := t.TempDir()
				target := filepath.Join(outside, "main.gts")
				writeProjectTestFile(t, outside, "main.gts", `print("outside");`)
				if err := os.Symlink(target, filepath.Join(root, "main.gts")); err != nil {
					t.Skipf("cannot create symlink: %v", err)
				}
			},
			wantMessage: "must stay inside the project directory",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if test.manifest != "" {
				writeProjectTestFile(t, root, "geats.yaml", test.manifest)
			}
			if test.prepare != nil {
				test.prepare(t, root)
			}
			stdout, stderr, code := runGeatsInDir(t, binary, root, "start")
			if code != 1 || stdout != "" || !strings.Contains(stderr, "error E0001:") ||
				!strings.Contains(stderr, test.wantMessage) {
				t.Fatalf("geats start = (%d, stdout=%q, stderr=%q), want error containing %q",
					code, stdout, stderr, test.wantMessage)
			}
		})
	}
}

func TestStartRequiresSeparatorForProgramArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"start", "argument"}, &stdout, &stderr); code != 2 {
		t.Fatalf("geats start with unseparated args exited %d, want 2; stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), `project arguments must follow "--"`) {
		t.Fatalf("unexpected error: %q", stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"start", "--help"}, &stdout, &stderr); code != 0 ||
		!strings.Contains(stdout.String(), "geats start [-- args...]") || stderr.Len() != 0 {
		t.Fatalf("geats start --help = (%d, stdout=%q, stderr=%q)", code, stdout.String(), stderr.String())
	}
}

func TestStartDoesNotSearchParentDirectories(t *testing.T) {
	binary := buildGeatsForProjectTest(t)
	parent := t.TempDir()
	writeProjectTestFile(t, parent, "geats.yaml", "entry: main.gts\n")
	writeProjectTestFile(t, parent, "main.gts", `print("parent project");`)
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runGeatsInDir(t, binary, child, "start")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "geats.yaml was not found") {
		t.Fatalf("geats start from child = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}
}

func buildGeatsForProjectTest(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "geats")
	command := exec.Command("go", "build", "-o", binary, ".")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	return binary
}

func writeProjectTestFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func runGeatsInDir(t *testing.T, binary, directory string, args ...string) (string, string, int) {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Dir = directory
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run geats %v: %v", args, err)
		}
		code = exitErr.ExitCode()
	}
	return stdout.String(), stderr.String(), code
}
