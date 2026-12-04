package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOSRunCapturesOutputAndExitCode(t *testing.T) {
	t.Setenv("GEATS_OS_TEST_HELPER", "1")
	workingDir := t.TempDir()
	resultPath := filepath.Join(t.TempDir(), "result.json")
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	source := fmt.Sprintf(`
import std from "std:os";
import std from "std:fs";
import std from "std:json";
let result = std.os.run(%q, ["-test.run=TestOSProcessHelper"], {"cwd": %q});
std.fs.writeFile(%q, std.json.encode(result));
`, program, workingDir, resultPath)
	if err := Run(source, "os-run.gts"); err != nil {
		t.Fatal(err)
	}

	encoded, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var output map[string]interface{}
	if err := json.Unmarshal(encoded, &output); err != nil {
		t.Fatal(err)
	}
	if output["exitCode"] != float64(7) ||
		output["stdout"] != "child stdout: "+workingDir+"\n" ||
		output["stderr"] != "child stderr\n" {
		t.Fatalf("unexpected process result: %#v", output)
	}
}

func TestOSProcessHelper(t *testing.T) {
	if os.Getenv("GEATS_OS_TEST_HELPER") != "1" {
		return
	}
	workingDir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stdout, "child stdout: "+workingDir)
	fmt.Fprintln(os.Stderr, "child stderr")
	os.Exit(7)
}

func TestRunWithArgsExposeArgumentsToStdOS(t *testing.T) {
	resultPath := filepath.Join(t.TempDir(), "args.json")
	source := fmt.Sprintf(`
import std from "std:os";
import std from "std:fs";
import std from "std:json";
std.fs.writeFile(%q, std.json.encode(std.os.args()));
`, resultPath)
	if err := RunWithArgs(source, "args.gts", []string{"first", "second"}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `["first","second"]` {
		t.Fatalf("unexpected program arguments: %s", got)
	}
}

func TestOSWorkingDirectoryAndPlatform(t *testing.T) {
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(original); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	}()

	module := osModule(&moduleRuntime{})
	if module["platform"] != runtime.GOOS || module["arch"] != runtime.GOARCH {
		t.Fatalf("unexpected platform information: %#v", module)
	}

	target := t.TempDir()
	chdir := module["chdir"].(func([]interface{}) (interface{}, error))
	if _, err := chdir([]interface{}{target}); err != nil {
		t.Fatal(err)
	}
	cwd := module["cwd"].(func([]interface{}) (interface{}, error))
	got, err := cwd(nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != target {
		t.Fatalf("cwd() = %q, want %q", got, target)
	}
}

func TestOSRunSurfacesStartErrors(t *testing.T) {
	program := filepath.Join(t.TempDir(), "missing-executable")
	if _, err := osRunBuiltin([]interface{}{program, []interface{}{}}); err == nil {
		t.Fatal("expected an error when the executable cannot be started")
	}
}
