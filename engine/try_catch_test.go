package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTryCatchHandlesThrownValuesAndRuntimeAndLibraryErrors(t *testing.T) {
	output := filepath.Join(t.TempDir(), "result.json")
	missingFile := filepath.Join(t.TempDir(), "missing.txt")
	filename := filepath.Join(t.TempDir(), "try-catch.gts")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";

let payload = { message: "custom" };
let caughtThrow = null;
function throwCustom(value) {
    throw value;
}
try {
    throwCustom(payload);
} catch (err) {
    err.caught = true;
    caughtThrow = err;
}

let runtimeError = null;
function failAtRuntime() {
    return 10 / 0;
}
try {
    failAtRuntime();
} catch (err) {
    runtimeError = err;
}

let libraryError = null;
try {
    std.fs.readFile(%q);
} catch (err) {
    libraryError = err;
}

let result = {
    "thrownValue": caughtThrow,
    "sameThrownObject": payload == caughtThrow,
    "runtimeCode": runtimeError.code,
    "runtimeType": runtimeError.type,
    "runtimeMessage": runtimeError.message,
    "runtimeLine": runtimeError.line,
    "libraryCode": libraryError.code,
    "libraryType": libraryError.type,
    "libraryMessage": libraryError.message,
    "libraryLine": libraryError.line
};
std.fs.writeFile(%q, std.json.encode(result));
`, missingFile, output)

	if err := Run(source, filename); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]interface{}
	if err := json.Unmarshal(got, &result); err != nil {
		t.Fatal(err)
	}
	if result["thrownValue"].(map[string]interface{})["caught"] != true || result["sameThrownObject"] != true {
		t.Errorf("catch did not receive the original thrown object: %#v", result["thrownValue"])
	}
	for key, expected := range map[string]interface{}{
		"runtimeCode":    "E3001",
		"runtimeType":    "runtime error",
		"runtimeMessage": "division by zero",
		"libraryCode":    "E5001",
		"libraryType":    "library error",
	} {
		if result[key] != expected {
			t.Errorf("%s = %#v, want %#v", key, result[key], expected)
		}
	}
	if result["runtimeLine"] != float64(lineNumberOf(source, "return 10 / 0;")) {
		t.Errorf("runtime error line = %#v", result["runtimeLine"])
	}
	if result["libraryLine"] != float64(lineNumberOf(source, "std.fs.readFile(")) {
		t.Errorf("library error line = %#v", result["libraryLine"])
	}
	if message, ok := result["libraryMessage"].(string); !ok || !strings.Contains(message, missingFile) {
		t.Errorf("unexpected library error message: %#v", result["libraryMessage"])
	}
}

func TestTryCatchRethrowAndFinallyAcrossControlFlow(t *testing.T) {
	output := filepath.Join(t.TempDir(), "result.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";

let count = 0;
function returnThroughFinally() {
    try {
        return 7;
    } finally {
        count = count + 1;
    }
}
let returned = returnThroughFinally();

try {
    count = count + 1;
} finally {
    count = count + 1;
}

while true {
    try {
        break;
    } finally {
        count = count + 10;
    }
}

for i in 1..3 {
    try {
        if i == 2 { continue; }
    } finally {
        count = count + 1;
    }
}

let rethrownCode = null;
try {
    try {
        let value = missingName;
    } catch (inner) {
        throw inner;
    }
} catch (outer) {
    rethrownCode = outer.code;
    count = count + 100;
} finally {
    count = count + 1000;
}

let replacement = null;
try {
    try {
        throw "original";
    } finally {
        throw "replacement";
    }
} catch (err) {
    replacement = err;
}

let result = {
    "count": count,
    "returned": returned,
    "rethrownCode": rethrownCode,
    "replacement": replacement
};
std.fs.writeFile(%q, std.json.encode(result));
`, output)

	if err := Run(source, "finally.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"count":1116,"replacement":"replacement","rethrownCode":"E3001","returned":7}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestUncaughtThrowReturnsLocatedRuntimeDiagnostic(t *testing.T) {
	err := Run("throw \"boom\";\n", "throw.gts")
	diagnostic, ok := err.(*DiagnosticError)
	if err == nil || !ok {
		t.Fatalf("got error %v, want DiagnosticError", err)
	}
	if diagnostic.Kind != "runtime error" || diagnostic.Message != "uncaught thrown value: boom" {
		t.Fatalf("unexpected diagnostic: %#v", diagnostic)
	}
	if diagnostic.Position.Filename != "throw.gts" || diagnostic.Position.Line != 1 || diagnostic.Position.Column != 1 {
		t.Fatalf("unexpected source position: %#v", diagnostic.Position)
	}
}

func TestTryRequiresCatchOrFinally(t *testing.T) {
	if err := Run("try { print(\"no handler\"); }\n", "invalid-try.gts"); err == nil {
		t.Fatal("expected try without catch or finally to fail")
	}
}

func TestCatchBindingDoesNotLeakOutsideCatch(t *testing.T) {
	err := Run(`
try {
    throw "value";
} catch (caught) {
    print(caught);
}
print(caught);
`, "catch-scope.gts")
	if err == nil || !strings.Contains(err.Error(), `undefined variable "caught"`) {
		t.Fatalf("got error %v, want catch binding to be out of scope", err)
	}
}

func TestFinallyRunsWhenRuntimeErrorIsNotCaught(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "finally-ran.txt")
	source := fmt.Sprintf(`
import std from "std:fs";
try {
    let value = 1 / 0;
} finally {
    std.fs.writeFile(%q, "done");
}
`, marker)
	if err := Run(source, "finally-error.gts"); err == nil {
		t.Fatal("expected the runtime error to remain unhandled")
	}
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "done" {
		t.Fatalf("finally wrote %q, want done", got)
	}
}

func TestFinallyWithoutCatchRunsAndPropagatesThrow(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "finally-ran.txt")
	source := fmt.Sprintf(`
import std from "std:fs";
try {
    throw "uncaught";
} finally {
    std.fs.writeFile(%q, "done");
}
`, marker)
	err := Run(source, "finally-throw.gts")
	diagnostic, ok := err.(*DiagnosticError)
	if !ok || diagnostic.Message != "uncaught thrown value: uncaught" {
		t.Fatalf("got error %v, want uncaught thrown value diagnostic", err)
	}
	got, readErr := os.ReadFile(marker)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != "done" {
		t.Fatalf("finally wrote %q, want done", got)
	}
}

func TestUncaughtThrowStillCleansUpSQLiteTransaction(t *testing.T) {
	directory := t.TempDir()
	databasePath := filepath.Join(directory, "cleanup.sqlite")
	resultPath := filepath.Join(directory, "result.txt")
	source := fmt.Sprintf(`
import std from "std:sqlite";
let db = std.sqlite.open(%q);
db.exec("CREATE TABLE records (value INTEGER)");
db.exec("INSERT INTO records VALUES (1)");
let tx = db.begin();
tx.exec("INSERT INTO records VALUES (2)");
throw "abort";
`, databasePath)
	if err := Run(source, "throw-cleanup.gts"); err == nil {
		t.Fatal("expected uncaught throw")
	}

	verify := fmt.Sprintf(`
import std from "std:sqlite";
import std from "std:fs";
let db = std.sqlite.open(%q);
let rows = db.query("SELECT COUNT(*) AS count FROM records");
std.fs.writeFile(%q, rows[0].count);
`, databasePath, resultPath)
	if err := Run(verify, "verify-cleanup.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "1" {
		t.Fatalf("got %q rows after rollback, want 1", got)
	}
}

func lineNumberOf(source, text string) int {
	index := strings.Index(source, text)
	if index < 0 {
		return 0
	}
	return strings.Count(source[:index], "\n") + 1
}
