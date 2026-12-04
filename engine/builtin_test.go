package engine

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
mkdir(pathJoin(root, "nested"));
writeFile(source, "geats");
copyFile(source, copy);
moveFile(copy, moved);
let result = {
    "exists": exists(source),
    "file": isFile(source),
    "dir": isDir(root),
    "size": fileSize(source),
    "contents": readFile(moved),
    "entries": listDir(root).length
};
writeFile(%q, json(result));
remove(source);
remove(moved);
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

func TestMathEnvironmentAndJSONBuiltins(t *testing.T) {
	t.Setenv("GEATS_TEST_VALUE", "from-env")
	env := NewEnv(nil)
	registerBuiltins(env)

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
		{"env", []interface{}{"GEATS_TEST_VALUE"}, "from-env"},
		{"env", []interface{}{"GEATS_MISSING_VALUE", "fallback"}, "fallback"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fn := env.values[test.name].(func([]interface{}) (interface{}, error))
			got, err := fn(test.args)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("got %#v, want %#v", got, test.want)
			}
		})
	}

	jsonFn := env.values["json"].(func([]interface{}) (interface{}, error))
	got, err := jsonFn([]interface{}{map[string]interface{}{"n": 2.0}})
	if err != nil || got != `{"n":2}` {
		t.Fatalf("json builtin got %#v, err=%v", got, err)
	}

	nowFn := env.values["now"].(func([]interface{}) (interface{}, error))
	now, err := nowFn(nil)
	if err != nil {
		t.Fatal(err)
	}
	if timestamp, ok := now.(int64); !ok || timestamp <= 0 {
		t.Fatalf("unexpected now() result: %#v", now)
	}

	minFn := env.values["min"].(func([]interface{}) (interface{}, error))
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

	response, err := httpReq([]interface{}{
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
