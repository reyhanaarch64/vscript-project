package engine

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestFormatIsCanonicalAndPreservesComments(t *testing.T) {
	source := `// module comment
function sum(a,b=2){let total=a+(b*2);return total;}
let value=sum(1);// trailing note
if value>2{print("ok");}else{print("no");}
`
	formatted, err := Format(source, "format.gts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(formatted, "// module comment\nfunction sum(a, b = 2) {\n") ||
		!strings.Contains(formatted, "let value = sum(1)\n// trailing note\n") {
		t.Fatalf("unexpected formatting or lost comments:\n%s", formatted)
	}
	again, err := Format(formatted, "format.gts")
	if err != nil {
		t.Fatal(err)
	}
	if formatted != again {
		t.Fatalf("format is not idempotent:\nfirst:\n%s\nsecond:\n%s", formatted, again)
	}
}

func TestFormatPreservesExpressionPrecedence(t *testing.T) {
	formatted, err := Format(`let value=1-(2-3);let nested=function(x){return x*2;};`, "precedence.gts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(formatted, "1 - (2 - 3)") {
		t.Fatalf("right-associated expression lost parentheses:\n%s", formatted)
	}
	if _, err := parseProgram(formatted, "precedence.gts"); err != nil {
		t.Fatalf("formatted source does not parse: %v", err)
	}
}

func TestFormatSupportsCollectionLoopsAndEscapedStrings(t *testing.T) {
	source := `import { add as sum } from "./math";export let text="a\n\"b";for index,value in [1,2]{print(index,value);}for i in 0..1{continue;}while false{}try{throw "oops";}catch(err){print(err);}finally{}`
	formatted, err := Format(source, "collections.gts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(formatted, `let text = "a\n\"b"`) ||
		!strings.Contains(formatted, "for index, value in [1, 2]") ||
		!strings.Contains(formatted, "for i in 0..1") ||
		!strings.Contains(formatted, "import { add as sum }") ||
		!strings.Contains(formatted, "finally {}") {
		t.Fatalf("formatter lost supported syntax:\n%s", formatted)
	}
	again, err := Format(formatted, "collections.gts")
	if err != nil || formatted != again {
		t.Fatalf("formatted source is not stable: err=%v\n%s\n%s", err, formatted, again)
	}
}

func TestFormatPreservesTemplateStringsAndCompoundAssignments(t *testing.T) {
	source := "let text=`hello ${name + 1} literal \\${name}`; value+=2; value-=1;"
	formatted, err := Format(source, "template-format.gts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(formatted, "${name + 1}") ||
		!strings.Contains(formatted, `\${name}`) ||
		!strings.Contains(formatted, "value += 2") ||
		!strings.Contains(formatted, "value -= 1") {
		t.Fatalf("formatter lost template or compound assignment syntax:\n%s", formatted)
	}
	again, err := Format(formatted, "template-format.gts")
	if err != nil || formatted != again {
		t.Fatalf("formatted source is not stable: err=%v\n%s\n%s", err, formatted, again)
	}
}

func TestFormatDistinguishesTemplateTextFromInterpolationComments(t *testing.T) {
	source := "let text=`outer ${`inner // literal`}`;\nlet message=`${name // actual comment\n}`;"
	formatted, err := Format(source, "template-comments.gts")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(formatted, "// literal") != 1 || strings.Count(formatted, "// actual comment") != 1 {
		t.Fatalf("formatter confused template text and interpolation comments:\n%s", formatted)
	}
}

func TestLintFindsUnusedShadowedAndArityIssues(t *testing.T) {
	source := `let unused = 1;
function calculate(value, optional = 0) {
    let result = value + optional;
    return result;
}
function nested() {
    let value = 2;
    function inner() {
        let value = 3;
        return value;
    }
    return inner();
}
calculate(1, 2, 3);
`
	issues, err := Lint(source, "lint.gts")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, issue := range issues {
		found[issue.Code] = true
	}
	if !found["L1001"] || !found["L1002"] || !found["L1003"] {
		t.Fatalf("expected unused, shadowing, and arity diagnostics, got %#v", issues)
	}
}

func TestLintCountsTemplateInterpolationReads(t *testing.T) {
	issues, err := Lint("let name = \"geats\"; let message = `hello ${name}`; print(message);", "template-lint.gts")
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("interpolation variable should count as a read: %#v", issues)
	}
}

func TestLintCountsCompoundAssignmentAsRead(t *testing.T) {
	issues, err := Lint("let count = 1; count += 2;", "compound-lint.gts")
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("compound assignment reads its target: %#v", issues)
	}
}

func TestLintDoesNotWarnForUsedOrExportedDeclarations(t *testing.T) {
	issues, err := Lint(`
export let publicValue = 1;
let used = publicValue;
print(used);
`, "clean.gts")
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 0 {
		t.Fatalf("unexpected lint issues: %#v", issues)
	}
}

func TestRunTestProvidesAssertionBuiltin(t *testing.T) {
	if err := RunTest(`assert(1 < 2, "ordered");`, "passing_test.gts"); err != nil {
		t.Fatal(err)
	}
	err := RunTest(`assert(false, "expected failure");`, "failing_test.gts")
	if err == nil || !strings.Contains(FormatError(err), "assertion failed: expected failure") {
		t.Fatalf("expected assertion failure, got %v", err)
	}
	if err := Run(`assert(true);`, "ordinary.gts"); err == nil {
		t.Fatal("assert should only be available to test programs")
	}
}

func TestRunTestClosesUnclosedServersAfterAssertions(t *testing.T) {
	source := `
import std from "std:http";
function handler(request) { return "ready"; }
let server = std.HttpServer(0, handler);
let response = std.HttpReq("GET", "http://" + server.address + "/");
assert(response.body == "ready");
`
	if err := RunTest(source, "http_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestRunWithTraceIncludesStatementLocations(t *testing.T) {
	var trace bytes.Buffer
	if err := RunWithTrace("let value = 1;\nvalue = value + 1;", "trace.gts", nil, &trace); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"trace.gts:1:1 let value", "trace.gts:2:1 assignment"} {
		if !strings.Contains(trace.String(), expected) {
			t.Errorf("trace is missing %q:\n%s", expected, trace.String())
		}
	}
}

func TestSessionKeepsStateAcrossChunksAndRecoversFromErrors(t *testing.T) {
	session, err := NewSessionWithResolver("<repl>", nil, FileModuleResolver{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Eval("let total = 2;"); err != nil {
		t.Fatal(err)
	}
	if err := session.Eval("total = total + 3;"); err != nil {
		t.Fatal(err)
	}
	if err := session.Eval("let broken = ;"); err == nil {
		t.Fatal("expected syntax error in one REPL chunk")
	}
	value, ok := session.env.Get("total")
	if !ok || value != float64(5) {
		t.Fatalf("persistent session value = %#v, want 5", value)
	}
	if !IsIncompleteInput("function unfinished() {") || IsIncompleteInput("let x = ;") {
		t.Fatal("REPL incomplete-input detection returned incorrect results")
	}
	var exitErr *ExitError
	if err := session.Eval("exit(4);"); !errors.As(err, &exitErr) || exitErr.Code != 4 {
		t.Fatalf("session exit = %v, want status 4", err)
	}
}
