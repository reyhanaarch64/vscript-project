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

func TestCLIEndToEndExitStatusAndStandardStreams(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "geats")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}

	source := filepath.Join(t.TempDir(), "exit.gts")
	program := `
import std from "std:os";
print(std.os.args()[0] + ":" + input());
try {
    exit(23);
} catch (err) {
    print("caught");
} finally {
    print("finally");
}
print("after");
`
	if err := os.WriteFile(source, []byte(program), 0600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary, source, "argument")
	command.Stdin = strings.NewReader("input line\n")
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 23 {
		t.Fatalf("CLI exit = %v, want status 23; stdout=%q stderr=%q", err, stdout.String(), stderr.String())
	}
	if got, want := stdout.String(), "argument:input line\nfinally\n"; got != want {
		t.Fatalf("CLI stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("CLI stderr = %q, want empty", stderr.String())
	}
}

func TestDeveloperToolCommandsEndToEnd(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "geats")
	command := exec.Command("go", "build", "-o", binary, ".")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	if _, err := os.Stat(binary); err != nil {
		t.Fatal(err)
	}
	run := func(args []string, input string) (string, string, int) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Stdin = strings.NewReader(input)
		var stdout, stderr bytes.Buffer
		command.Stdout = &stdout
		command.Stderr = &stderr
		err := command.Run()
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("run %v: %v", args, err)
			}
			code = exitErr.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}

	root := t.TempDir()
	formatFile := filepath.Join(root, "format.gts")
	if err := os.WriteFile(formatFile, []byte("let value=1; // keep me\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := run([]string{"fmt", "--check", formatFile}, "")
	if code != 1 || !strings.Contains(stderr, "not formatted") {
		t.Fatalf("fmt --check = (%d, %q)", code, stderr)
	}
	_, stderr, code = run([]string{"fmt", formatFile}, "")
	if code != 0 || stderr != "" {
		t.Fatalf("fmt = (%d, %q)", code, stderr)
	}
	_, stderr, code = run([]string{"fmt", "--check", formatFile}, "")
	if code != 0 || stderr != "" {
		t.Fatalf("fmt --check after formatting = (%d, %q)", code, stderr)
	}

	lintFile := filepath.Join(root, "lint.gts")
	if err := os.WriteFile(lintFile, []byte("let unused = 1;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, stderr, code = run([]string{"lint", lintFile}, "")
	if code != 1 || !strings.Contains(stderr, "L1001") {
		t.Fatalf("lint = (%d, %q)", code, stderr)
	}

	testDir := filepath.Join(root, "tests")
	if err := os.Mkdir(testDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "pass_test.gts"), []byte("assert(2 + 2 == 4);\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(testDir, "fail_test.gts"), []byte(`assert(false, "expected");`), 0600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := run([]string{"test", testDir}, "")
	if code != 1 || !strings.Contains(stdout, "1 passed, 1 failed") ||
		!strings.Contains(stdout, "PASS ") || !strings.Contains(stderr, "assertion failed: expected") {
		t.Fatalf("test runner = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}

	traceFile := filepath.Join(root, "trace.gts")
	if err := os.WriteFile(traceFile, []byte("let value = 1;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code = run([]string{"trace", traceFile}, "")
	if code != 0 || stdout != "" || !strings.Contains(stderr, "trace.gts:1:1 let value") {
		t.Fatalf("trace = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}

	stdout, stderr, code = run([]string{"repl"},
		"let value = 1\nvalue = value + 1\nprint(value)\nif value > 1 {\nprint(\"multi\")\n}\nprint(input())\nuser line\nexit(9)\n")
	if code != 9 || stderr != "" || !strings.Contains(stdout, "geats> ") ||
		!strings.Contains(stdout, "2\n") || !strings.Contains(stdout, "multi\n") ||
		!strings.Contains(stdout, "user line\n") {
		t.Fatalf("repl = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}
}

func TestInlineEvalAndSyntaxCheckCommands(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "geats")
	command := exec.Command("go", "build", "-o", binary, ".")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	runInDir := func(dir string, args ...string) (string, string, int) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Dir = dir
		var stdout, stderr bytes.Buffer
		command.Stdout = &stdout
		command.Stderr = &stderr
		err := command.Run()
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("run %v: %v", args, err)
			}
			code = exitErr.ExitCode()
		}
		return stdout.String(), stderr.String(), code
	}
	run := func(args ...string) (string, string, int) {
		return runInDir("", args...)
	}

	stdout, stderr, code := run("-e", `import std from "std:os"; print(std.os.args()[0]);`, "argument")
	if code != 0 || stderr != "" || stdout != "argument\n" {
		t.Fatalf("inline eval = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}
	stdout, stderr, code = run("-e")
	if code != 2 || !strings.Contains(stderr, "-e requires inline Geats code") {
		t.Fatalf("empty inline eval = (%d, %q)", code, stderr)
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "good.gts"), []byte(`import std from "std:not-installed"; print("never execute");`), 0600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(nested, "broken.gts")
	if err := os.WriteFile(broken, []byte("let value = ;\n"), 0600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code = run("--check", filepath.Join(root, "*"))
	if code != 0 || stderr != "" || !strings.Contains(stdout, "passed (1 file(s))") {
		t.Fatalf("non-recursive syntax check = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}
	stdout, stderr, code = runInDir(root, "--check")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "passed (1 file(s))") {
		t.Fatalf("default syntax check = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}
	stdout, stderr, code = run("-c", "-r", root)
	if code != 1 || !strings.Contains(stderr, "E2001") || !strings.Contains(stderr, broken+":1:13") {
		t.Fatalf("recursive syntax check = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}
	stdout, stderr, code = runInDir(root, "-c", "-r")
	if code != 1 || !strings.Contains(stderr, "nested/broken.gts:1:13") {
		t.Fatalf("recursive default syntax check = (%d, stdout=%q, stderr=%q)", code, stdout, stderr)
	}
}

func TestHelpIsInEnglish(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("got exit code %d, want 0; stderr: %s", code, stderr.String())
	}
	for _, expected := range []string{"Usage:", "geats <file.gts>", "-e <code>", "--check|-c", "--help", "--version"} {
		if !strings.Contains(stdout.String(), expected) {
			t.Errorf("help output does not contain %q:\n%s", expected, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "penggunaan") {
		t.Fatalf("help output contains non-English text: %s", stdout.String())
	}
}

func TestErrorFormattingSupportsRedColor(t *testing.T) {
	formatted := formatError(errors.New("sample failure"), true)
	if !strings.HasPrefix(formatted, "\x1b[31merror E9001: sample failure") || !strings.HasSuffix(formatted, "\x1b[0m") {
		t.Fatalf("unexpected colored error: %q", formatted)
	}
}

func TestSyntaxDiagnosticIncludesLocationAndSource(t *testing.T) {
	file := filepath.Join(t.TempDir(), "syntax.gts")
	if err := os.WriteFile(file, []byte("let value = ;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{file}, &stdout, &stderr); code != 1 {
		t.Fatalf("got exit code %d, want 1", code)
	}
	for _, expected := range []string{"E2001", "expected an expression", file + ":1:13"} {
		if !strings.Contains(stderr.String(), expected) {
			t.Errorf("diagnostic does not contain %q:\n%s", expected, stderr.String())
		}
	}
	for _, unwanted := range []string{"-->", "|", "^"} {
		if strings.Contains(stderr.String(), unwanted) {
			t.Errorf("diagnostic contains visual marker %q:\n%s", unwanted, stderr.String())
		}
	}
}

func TestLexicalDiagnosticIncludesLocation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "lexer.gts")
	if err := os.WriteFile(file, []byte("let value = @;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{file}, &stdout, &stderr); code != 1 {
		t.Fatalf("got exit code %d, want 1", code)
	}
	for _, expected := range []string{"E1001", "unexpected character '@'", file + ":1:13"} {
		if !strings.Contains(stderr.String(), expected) {
			t.Errorf("diagnostic does not contain %q:\n%s", expected, stderr.String())
		}
	}
}

func TestRuntimeDiagnosticPointsToFailingOperator(t *testing.T) {
	file := filepath.Join(t.TempDir(), "runtime.gts")
	if err := os.WriteFile(file, []byte("let value = 10 / 0;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{file}, &stdout, &stderr); code != 1 {
		t.Fatalf("got exit code %d, want 1", code)
	}
	for _, expected := range []string{"E3001", "division by zero", file + ":1:16"} {
		if !strings.Contains(stderr.String(), expected) {
			t.Errorf("diagnostic does not contain %q:\n%s", expected, stderr.String())
		}
	}
}

func TestImportedModuleDiagnosticPointsToModuleSource(t *testing.T) {
	dir := t.TempDir()
	module := filepath.Join(dir, "broken.gts")
	file := filepath.Join(dir, "main.gts")
	if err := os.WriteFile(module, []byte("let value = ;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("import { value } from \"./broken.gts\";\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{file}, &stdout, &stderr); code != 1 {
		t.Fatalf("got exit code %d, want 1", code)
	}
	for _, expected := range []string{"E2001", module + ":1:13", "expected an expression"} {
		if !strings.Contains(stderr.String(), expected) {
			t.Errorf("diagnostic does not contain %q:\n%s", expected, stderr.String())
		}
	}
}

func TestStandardLibraryErrorPointsToCallSite(t *testing.T) {
	file := filepath.Join(t.TempDir(), "library.gts")
	source := "import std from \"std:sqlite\";\n" +
		"let db = std.sqlite.open(\":memory:\");\n" +
		"db.query(\"select * from missing_table\");\n"
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{file}, &stdout, &stderr); code != 1 {
		t.Fatalf("got exit code %d, want 1", code)
	}
	for _, expected := range []string{"E5001", "SQLite query failed", file + ":3:1", "no such table"} {
		if !strings.Contains(stderr.String(), expected) {
			t.Errorf("diagnostic does not contain %q:\n%s", expected, stderr.String())
		}
	}
}

func TestImportNameConflictPointsToImport(t *testing.T) {
	dir := t.TempDir()
	module := filepath.Join(dir, "math.gts")
	file := filepath.Join(dir, "main.gts")
	if err := os.WriteFile(module, []byte("export function add(a, b) { return a + b; }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source := "let value = 1;\nimport { add as value } from \"./math.gts\";\n"
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{file}, &stdout, &stderr); code != 1 {
		t.Fatalf("got exit code %d, want 1", code)
	}
	for _, expected := range []string{"E4001", `import name "value" is already declared`, file + ":2:1"} {
		if !strings.Contains(stderr.String(), expected) {
			t.Errorf("diagnostic does not contain %q:\n%s", expected, stderr.String())
		}
	}
}
