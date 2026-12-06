package engine

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilesystemBuiltins(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "nested", "source.txt")
	copy := filepath.Join(root, "copy.txt")
	moved := filepath.Join(root, "moved.txt")
	resultPath := filepath.Join(root, "result.json")
	program := fmt.Sprintf(`
let source = %q;
let copy = %q;
let moved = %q;
let root = %q;
import std from "std:fs";
import std from "std:path";
import std from "std:json";
std.fs.mkdir(std.path.join(root, "nested"));
std.fs.writeFile(source, "geats");
std.fs.copyFile(source, copy);
std.fs.moveFile(copy, moved);
let result = {
    "exists": std.fs.exists(source),
    "file": std.fs.isFile(source),
    "dir": std.fs.isDir(root),
    "size": std.fs.fileSize(source),
    "contents": std.fs.readFile(moved),
    "entries": std.fs.listDir(root).length
};
std.fs.writeFile(%q, std.json.encode(result));
std.fs.remove(source);
std.fs.remove(moved);
`, source, copy, moved, root, resultPath)

	if err := Run(program, "filesystem.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"contents":"geats","dir":true,"entries":2,"exists":true,"file":true,"size":5}` {
		t.Fatalf("unexpected filesystem result: %s", got)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("remove did not remove source: %v", err)
	}
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Fatalf("remove did not remove moved file: %v", err)
	}
}

func TestFilesystemStatBuiltinsReturnErrorsExceptForMissingPaths(t *testing.T) {
	module := filesystemModule()
	for _, name := range []string{"exists", "isFile", "isDir"} {
		fn := module[name].(func([]interface{}) (interface{}, error))
		if got, err := fn([]interface{}{filepath.Join(t.TempDir(), "missing")}); err != nil || got != false {
			t.Errorf("%s on a missing path = (%v, %v), want (false, nil)", name, got, err)
		}
		if _, err := fn([]interface{}{"bad\x00path"}); err == nil {
			t.Errorf("%s should surface a stat error", name)
		}
	}
}

func TestFilesystemRelativePathsUseCurrentWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(original); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	}()

	if err := Run(`
import std from "std:fs";
std.fs.writeFile("relative.txt", "cwd");
`, "relative-path.gts"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "relative.txt")); err != nil || string(got) != "cwd" {
		t.Fatalf("relative filesystem path read %q, err=%v", got, err)
	}
}

func TestMathEnvironmentAndJSONBuiltins(t *testing.T) {
	t.Setenv("GEATS_TEST_VALUE", "from-env")
	mathLib := mathModule()

	tests := []struct {
		name string
		args []interface{}
		want interface{}
	}{
		{"clamp", []interface{}{12.0, 0.0, 10.0}, 10.0},
		{"lerp", []interface{}{2.0, 6.0, 0.5}, 4.0},
		{"abs", []interface{}{-3.0}, 3.0},
		{"floor", []interface{}{3.9}, 3.0},
		{"ceil", []interface{}{3.1}, 4.0},
		{"sqrt", []interface{}{9.0}, 3.0},
		{"sin", []interface{}{0.0}, 0.0},
		{"cos", []interface{}{0.0}, 1.0},
		{"tan", []interface{}{0.0}, 0.0},
		{"min", []interface{}{3.0, 1.0, 2.0}, 1.0},
		{"max", []interface{}{3.0, 1.0, 2.0}, 3.0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fn := mathLib[test.name].(func([]interface{}) (interface{}, error))
			got, err := fn(test.args)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("got %#v, want %#v", got, test.want)
			}
		})
	}

	envFn := environmentModule()["get"].(func([]interface{}) (interface{}, error))
	if got, err := envFn([]interface{}{"GEATS_TEST_VALUE"}); err != nil || got != "from-env" {
		t.Fatalf("env builtin got %#v, err=%v", got, err)
	}
	if got, err := envFn([]interface{}{"GEATS_MISSING_VALUE", "fallback"}); err != nil || got != "fallback" {
		t.Fatalf("env fallback got %#v, err=%v", got, err)
	}

	jsonFn := jsonModule()["encode"].(func([]interface{}) (interface{}, error))
	got, err := jsonFn([]interface{}{map[string]interface{}{"n": 2.0}})
	if err != nil || got != `{"n":2}` {
		t.Fatalf("json builtin got %#v, err=%v", got, err)
	}

	nowFn := timeModule()["now"].(func([]interface{}) (interface{}, error))
	now, err := nowFn(nil)
	if err != nil {
		t.Fatal(err)
	}
	if timestamp, ok := now.(int64); !ok || timestamp <= 0 {
		t.Fatalf("unexpected now() result: %#v", now)
	}

	minFn := mathLib["min"].(func([]interface{}) (interface{}, error))
	if _, err := minFn([]interface{}{"not-a-number"}); err == nil {
		t.Fatal("min should reject nonnumeric input")
	}
}

func TestHTTPBuiltin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("got method %q", r.Method)
		}

		if got := r.Header.Get("X-Test"); got != "present" {
			t.Errorf("got custom header %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("got content type %q", got)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		if body["name"] != "geats" {
			t.Errorf("got request body %#v", body)
		}
		w.Header().Set("X-Reply", "ok")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
	}))
	defer server.Close()

	response, err := httpReqBuiltin([]interface{}{
		"POST",
		server.URL,
		map[string]interface{}{"name": "geats"},
		map[string]interface{}{"X-Test": "present"},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := response.(map[string]interface{})
	if result["status"] != float64(http.StatusCreated) || result["ok"] != true || result["body"] != "created" {
		t.Fatalf("unexpected response: %#v", result)
	}
	headers := result["headers"].(map[string]interface{})
	if headers["x-reply"] != "ok" {
		t.Fatalf("response headers missing: %#v", headers)
	}
}

func TestHTTPBuiltinPreservesRepeatedHeadersAndHonorsResponseLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("X-Multi", "first")
		w.Header().Add("X-Multi", "second")
		_, _ = w.Write([]byte("123456"))
	}))
	defer server.Close()

	response, err := httpReqBuiltin([]interface{}{
		"GET",
		server.URL,
		nil,
		map[string]interface{}{},
		map[string]interface{}{"maxResponseBytes": 6.0, "timeoutMs": 1000.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := response.(map[string]interface{})
	values := result["headerValues"].(map[string]interface{})["x-multi"].(*geatsArray)
	if len(*values) != 2 || (*values)[0] != "first" || (*values)[1] != "second" {
		t.Fatalf("repeated response headers were not preserved: %#v", *values)
	}
	if result["headers"].(map[string]interface{})["x-multi"] != "first" {
		t.Fatal("legacy headers field should continue returning the first value")
	}

	_, err = httpReqBuiltin([]interface{}{
		"GET", server.URL, nil, map[string]interface{}{},
		map[string]interface{}{"maxResponseBytes": 5.0},
	})
	if err == nil || !strings.Contains(err.Error(), "exceeds the 5-byte limit") {
		t.Fatalf("expected configured response limit error, got %v", err)
	}
}

func TestHTTPBuiltinValidatesOptions(t *testing.T) {
	for _, options := range []interface{}{
		"invalid",
		map[string]interface{}{"unknown": 1.0},
		map[string]interface{}{"timeoutMs": 0.0},
		map[string]interface{}{"timeoutMs": 1.5},
		map[string]interface{}{"maxResponseBytes": float64(maxHTTPResponseLimit + 1)},
	} {
		if _, _, err := httpClientOptions([]interface{}{"GET", "http://example.test", nil, map[string]interface{}{}, options}); err == nil {
			t.Errorf("expected invalid HTTP options %#v to fail", options)
		}
	}
}

func TestHTTPBuiltinEncodesGeatsArrayAsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		if got := string(body); got != `["geats",2]` {
			t.Errorf("request body = %q, want JSON array", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content type = %q, want application/json", got)
		}
	}))
	defer server.Close()

	_, err := httpReqBuiltin([]interface{}{
		"POST",
		server.URL,
		newGeatsArray([]interface{}{"geats", 2.0}),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPrintOutputStreams(t *testing.T) {
	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	oldStdout, oldStderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = stdoutWriter, stderrWriter
	runErr := Run(`
print("legacy", 1);
print.out("explicit", "stdout");
print.err("explicit", "stderr");
`, "print-streams.gts")
	os.Stdout, os.Stderr = oldStdout, oldStderr
	if err := stdoutWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := stderrWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if runErr != nil {
		t.Fatal(runErr)
	}

	stdout, err := io.ReadAll(stdoutReader)
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := io.ReadAll(stderrReader)
	if err != nil {
		t.Fatal(err)
	}
	if string(stdout) != "legacy 1\nexplicit stdout\n" {
		t.Fatalf("unexpected stdout: %q", stdout)
	}
	if string(stderr) != "explicit stderr\n" {
		t.Fatalf("unexpected stderr: %q", stderr)
	}
}

func TestInputReadsLinesAndReturnsNullAtEOF(t *testing.T) {
	stdinReader, stdinWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(stdinWriter, "hana\nbaris terakhir"); err != nil {
		t.Fatal(err)
	}
	if err := stdinWriter.Close(); err != nil {
		t.Fatal(err)
	}
	stdoutReader, stdoutWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	oldStdin, oldStdout := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = stdinReader, stdoutWriter
	runErr := Run(`
let first = input("nama: ");
let second = input();
let eof = input();
print(first, second, eof == null);
`, "input.gts")
	os.Stdin, os.Stdout = oldStdin, oldStdout
	if err := stdinReader.Close(); err != nil {
		t.Fatal(err)
	}
	if err := stdoutWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if runErr != nil {
		t.Fatal(runErr)
	}

	output, err := io.ReadAll(stdoutReader)
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != "nama: hana baris terakhir true\n" {
		t.Fatalf("unexpected input output: %q", output)
	}
}

func TestStandardModulesRemainExplicitlyImported(t *testing.T) {
	if err := Run(`sqrt(9);`, "missing-stdlib-import.gts"); err == nil {
		t.Fatal("math standard module should still require an explicit import")
	}
	if err := Run(`import std from "std:io";`, "removed-io-module.gts"); err == nil {
		t.Fatal("output should be a core builtin, not a standard module")
	}
}

func TestHTTPServerAndClientRoundTrip(t *testing.T) {
	resultPath := filepath.Join(t.TempDir(), "response.json")
	source := fmt.Sprintf(`
import std from "std:HttpReq";
import std from "std:httpServer";
import std from "std:fs";
import std from "std:json";
function handler(request) {
    return {
        "status": 201,
        "headers": { "x-geats": "local" },
        "body": request.method + " " + request.path + " " + request.query["name"]
    };
}
let server = std.HttpServer(0, handler);
let response = std.HttpReq("GET", "http://" + server.address + "/hello?name=geats");
let address = server.address;
let port = server.port;
server.close();
std.fs.writeFile(%q, std.json.encode({
    "address": address,
    "port": port,
    "status": response.status,
    "body": response.body,
    "header": response.headers["x-geats"]
}));
`, resultPath)

	if err := Run(source, "http-server-test.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(got, &result); err != nil {
		t.Fatal(err)
	}
	address, ok := result["address"].(string)
	if !ok || !strings.HasPrefix(address, "127.0.0.1:") {
		t.Fatalf("server should bind loopback by default, got %#v", result["address"])
	}
	if result["port"] == float64(0) || result["status"] != float64(http.StatusCreated) ||
		result["body"] != "GET /hello geats" || result["header"] != "local" {
		t.Fatalf("unexpected request/response round trip: %#v", result)
	}
}

func TestHTTPServerLogsAsyncHandlerErrorsWithSourceAndStack(t *testing.T) {
	tests := []struct {
		name        string
		handlerBody string
		imports     string
		wantCode    string
		wantMessage string
	}{
		{
			name:        "runtime",
			handlerBody: `return divide();`,
			imports:     `function divide() { return 1 / 0; }`,
			wantCode:    "E3001",
			wantMessage: "division by zero",
		},
		{
			name:        "library",
			handlerBody: `return std.fs.readFile(%q);`,
			imports:     `import std from "std:fs";`,
			wantCode:    "E5001",
			wantMessage: "no such file",
		},
		{
			name:        "throw",
			handlerBody: `throw "async boom";`,
			wantCode:    "E3001",
			wantMessage: "uncaught thrown value: async boom",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			missingFile := filepath.Join(t.TempDir(), "missing.txt")
			handlerBody := test.handlerBody
			if strings.Contains(handlerBody, "%q") {
				handlerBody = fmt.Sprintf(handlerBody, missingFile)
			}
			logPath := filepath.Join(t.TempDir(), "stderr.log")
			logFile, err := os.Create(logPath)
			if err != nil {
				t.Fatal(err)
			}
			oldStderr := os.Stderr
			os.Stderr = logFile
			source := fmt.Sprintf(`
import std from "std:http";
%s
function makeHandler() {
    function handler(request) {
        %s
    }
    return handler;
}
let handler = makeHandler();
let server = std.HttpServer(0, handler);
let response = std.HttpReq("GET", "http://" + server.address + "/");
server.close();
if response.status != 500 {
    throw "expected HTTP 500";
}
`, test.imports, handlerBody)
			runErr := Run(source, "async-handler.gts")
			os.Stderr = oldStderr
			if closeErr := logFile.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if runErr != nil {
				t.Fatal(runErr)
			}
			log, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatal(err)
			}
			text := string(log)
			if !strings.Contains(text, test.wantCode) || !strings.Contains(text, test.wantMessage) ||
				!strings.Contains(text, "async-handler.gts:") || !strings.Contains(text, "in handler") {
				t.Fatalf("async handler diagnostic lacks source, code, message, or stack: %s", text)
			}
			if strings.Contains(text, "in makeHandler") {
				t.Fatalf("async handler inherited a stale function frame: %s", text)
			}
			if test.name == "runtime" && !strings.Contains(text, "in divide called at async-handler.gts:") {
				t.Fatalf("nested async stack missing: %s", text)
			}
		})
	}
}

func TestHTTPServerClosesWhenProgramThrows(t *testing.T) {
	addressPath := filepath.Join(t.TempDir(), "server-address.txt")
	source := fmt.Sprintf(`
import std from "std:http";
import std from "std:fs";
function handler(request) { return "ok"; }
let server = std.HttpServer(0, handler);
std.fs.writeFile(%q, server.address);
throw "stop";
`, addressPath)
	if err := Run(source, "http-cleanup.gts"); err == nil {
		t.Fatal("expected uncaught throw")
	}
	address, err := os.ReadFile(addressPath)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", string(address))
	if err != nil {
		t.Fatalf("HTTP server listener was not closed after throw: %v", err)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestHTTPServerValidatesPortAndResponse(t *testing.T) {
	runtime := &moduleRuntime{}
	createServer := httpServerBuiltin(runtime)
	if _, err := createServer([]interface{}{-1.0, &Function{}}); err == nil {
		t.Fatal("server should reject invalid port")
	}
	for _, port := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e100} {
		if _, err := createServer([]interface{}{port, &Function{}}); err == nil {
			t.Errorf("server should reject non-finite or out-of-range port %v", port)
		}
	}
	if _, err := normalizeHTTPResponse(map[string]interface{}{"status": "invalid"}); err == nil {
		t.Fatal("server should reject invalid response status")
	}
	for _, status := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e100} {
		if _, err := normalizeHTTPResponse(map[string]interface{}{"status": status}); err == nil {
			t.Errorf("server should reject non-finite or out-of-range response status %v", status)
		}
	}
}
