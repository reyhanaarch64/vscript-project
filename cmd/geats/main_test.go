package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	for _, expected := range []string{"Usage:", "geats <file.gts>", "-e <code>", "--check|-c", "geats start", "geats serve", "--debug-mode", "--help", "--version"} {
		if !strings.Contains(stdout.String(), expected) {
			t.Errorf("help output does not contain %q:\n%s", expected, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "geats -u") || strings.Contains(stdout.String(), "--update") {
		t.Fatalf("help output advertises the removed updater: %s", stdout.String())
	}
	if strings.Contains(stdout.String(), "penggunaan") {
		t.Fatalf("help output contains non-English text: %s", stdout.String())
	}
}

func TestServeOptionParsing(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want serveOptions
	}{
		{
			name: "defaults",
			want: serveOptions{directory: ".", bind: "127.0.0.1", port: 8080},
		},
		{
			name: "short options",
			args: []string{"-p", "9000", "-d", "public", "-b", "0.0.0.0"},
			want: serveOptions{directory: "public", bind: "0.0.0.0", port: 9000},
		},
		{
			name: "long options with equals",
			args: []string{"--directory=site", "--port=0", "--bind=::1"},
			want: serveOptions{directory: "site", bind: "::1", port: 0},
		},
		{
			name: "debug mode",
			args: []string{"--debug-mode"},
			want: serveOptions{directory: ".", bind: "127.0.0.1", port: 8080, debug: true},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, help, err := parseServeArgs(test.args)
			if err != nil || help || got != test.want {
				t.Fatalf("parseServeArgs(%v) = (%+v, %t, %v), want (%+v, false, nil)", test.args, got, help, err, test.want)
			}
		})
	}
	for _, args := range [][]string{
		{"--unknown"},
		{"--port"},
		{"--port", "nope"},
		{"--port", "65536"},
		{"--directory", ""},
		{"--debug-mode=true"},
		{"public"},
	} {
		if _, _, err := parseServeArgs(args); err == nil {
			t.Errorf("parseServeArgs(%v) succeeded, want an error", args)
		}
	}
	if _, help, err := parseServeArgs([]string{"--help"}); err != nil || !help {
		t.Fatalf("parseServeArgs(--help) = (help=%t, err=%v), want help", help, err)
	}
}

func TestServeCommandServesFilesAndDirectoryListings(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "geats")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}

	root := t.TempDir()
	subdirectory := filepath.Join(root, "assets")
	if err := os.Mkdir(subdirectory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("<h1>geats</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subdirectory, "sample.txt"), []byte("listed file"), 0600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, "serve", "--directory", root, "--bind", "127.0.0.1", "--port", "0", "--debug-mode")
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderrPipe, err := command.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = command.Wait()
	}()
	outputReader := bufio.NewReader(stdout)
	startup, err := outputReader.ReadString('\n')
	if err != nil {
		errorOutput, _ := io.ReadAll(stderrPipe)
		t.Fatalf("server did not start: %v; stderr=%q", err, errorOutput)
	}
	if !strings.HasPrefix(startup, "Serving HTTP on 127.0.0.1 port ") || !strings.Contains(startup, " (http://127.0.0.1:") || !strings.HasSuffix(strings.TrimSpace(startup), "...") {
		t.Fatalf("unexpected startup message: %q", startup)
	}
	urlStart := strings.Index(startup, "(http://")
	urlEnd := strings.Index(startup[urlStart:], ")")
	baseURL := strings.TrimSuffix(startup[urlStart+1:urlStart+urlEnd], "/")
	client := &http.Client{Timeout: 3 * time.Second}
	logLines := make(chan string, 32)
	errorLines := make(chan string, 32)
	go func() {
		scanner := bufio.NewScanner(outputReader)
		for scanner.Scan() {
			logLines <- scanner.Text()
		}
		close(logLines)
	}()
	go func() {
		scanner := bufio.NewScanner(stderrPipe)
		for scanner.Scan() {
			errorLines <- scanner.Text()
		}
		close(errorLines)
	}()

	get := func(path string) (*http.Response, string) {
		t.Helper()
		response, err := client.Get(baseURL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatalf("read GET %s response: %v", path, err)
		}
		return response, string(body)
	}
	response, body := get("/")
	if response.StatusCode != http.StatusOK || !strings.Contains(body, "<h1>geats</h1>") {
		t.Fatalf("GET / = (%d, %q), want index file", response.StatusCode, body)
	}
	for _, expected := range []string{"__geats_debug", "XMLHttpRequest", "window.fetch"} {
		if !strings.Contains(body, expected) {
			t.Errorf("debug-mode HTML does not include %q", expected)
		}
	}
	awaitLog := func(want string) string {
		t.Helper()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		var seen []string
		for {
			select {
			case line, ok := <-logLines:
				if !ok {
					t.Fatalf("server exited before logging %q; logs=%q", want, seen)
				}
				seen = append(seen, line)
				if strings.Contains(line, want) {
					return line
				}
			case <-timer.C:
				t.Fatalf("timed out waiting for server log %q; logs=%q", want, seen)
			}
		}
	}
	requestLog := awaitLog(`"GET / HTTP/1.1" 200 -`)
	if !strings.Contains(requestLog, " - - [") {
		t.Errorf("request log does not match Python-style format: %q", requestLog)
	}
	response, body = get("/assets/")
	if response.StatusCode != http.StatusOK || !strings.Contains(body, "sample.txt") {
		t.Fatalf("GET /assets/ = (%d, %q), want directory listing", response.StatusCode, body)
	}
	response, body = get("/assets/sample.txt")
	if response.StatusCode != http.StatusOK || body != "listed file" || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("GET /assets/sample.txt = (%d, %q, %q), want the file with a text/plain content type",
			response.StatusCode, body, response.Header.Get("Content-Type"))
	}
	response, _ = get("/missing.txt")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("GET /missing.txt status = %d, want 404", response.StatusCode)
	}
	request, err := http.NewRequest(http.MethodHead, baseURL+"/index.html", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err = client.Do(request)
	if err != nil {
		t.Fatalf("HEAD /index.html: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("HEAD /index.html status = %d, want 200", response.StatusCode)
	}
	request, err = http.NewRequest(http.MethodPost, baseURL+"/index.html", strings.NewReader("ignored"))
	if err != nil {
		t.Fatal(err)
	}
	response, err = client.Do(request)
	if err != nil {
		t.Fatalf("POST /index.html: %v", err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /index.html status = %d, want 405", response.StatusCode)
	}
	_ = awaitLog(`"POST /index.html HTTP/1.1" 405 -`)

	report := func(kind, message string) {
		t.Helper()
		payload, err := json.Marshal(map[string]string{"type": kind, "message": message})
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPost, baseURL+"/__geats_debug", bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			t.Fatalf("POST debug report: %v", err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusNoContent {
			t.Fatalf("debug report status = %d, want 204", response.StatusCode)
		}
	}
	report("console.log", "browser log")
	if line := awaitLog("[browser console.log] browser log"); !strings.Contains(line, "[browser console.log]") {
		t.Fatalf("console.log should be written to stdout, got %q", line)
	}
	report("network.error", "failed request")
	report("error", "script failed")
	awaitError := func(want string) string {
		t.Helper()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for {
			select {
			case line, ok := <-errorLines:
				if !ok {
					t.Fatalf("server exited before writing stderr log %q", want)
				}
				if strings.Contains(line, want) {
					return line
				}
			case <-timer.C:
				t.Fatalf("timed out waiting for stderr log %q", want)
			}
		}
	}
	if line := awaitError("[browser network.error]"); !strings.Contains(line, "failed request") {
		t.Fatalf("network error was not routed to stderr: %q", line)
	}
	if line := awaitError("[browser error]"); !strings.Contains(line, "script failed") {
		t.Fatalf("JavaScript error was not routed to stderr: %q", line)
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
