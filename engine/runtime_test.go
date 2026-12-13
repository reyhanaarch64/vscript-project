package engine

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExitSignalRunsFinallyAndCannotBeCaught(t *testing.T) {
	root := t.TempDir()
	caughtPath := filepath.Join(root, "caught.txt")
	finallyPath := filepath.Join(root, "finally.txt")
	afterPath := filepath.Join(root, "after.txt")
	source := fmt.Sprintf(`
import std from "std:fs";
function stop() { exit(23); }
try {
    stop();
} catch (err) {
    std.fs.writeFile(%q, "caught");
} finally {
    std.fs.writeFile(%q, "finally");
}
std.fs.writeFile(%q, "after");
`, caughtPath, finallyPath, afterPath)

	err := Run(source, "exit.gts")
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 23 || exitErr.CleanupError != nil {
		t.Fatalf("Run() error = %#v, want exit status 23 with successful cleanup", err)
	}
	if got, err := os.ReadFile(finallyPath); err != nil || string(got) != "finally" {
		t.Fatalf("finally result = %q, err=%v", got, err)
	}
	for _, path := range []string{caughtPath, afterPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s should not have been created, stat error=%v", path, err)
		}
	}
}

func TestExitBuiltinRejectsInvalidStatus(t *testing.T) {
	for _, value := range []interface{}{-1.0, 256.0, 1.5, true, "1"} {
		if _, err := exitBuiltin([]interface{}{value}); err == nil {
			t.Errorf("exit(%v) should be rejected", value)
		}
	}
}

func TestTypeOfBuiltinReportsGeatsValueTypes(t *testing.T) {
	source := `
function greet(name) { return name; }
let values = [
    typeOf(null),
    typeOf(true),
    typeOf(42),
    typeOf("geats"),
    typeOf([1, 2]),
    typeOf({"name": "geats"}),
    typeOf(greet),
    typeOf(print),
    typeOf(print.out)
];
if values != ["null", "boolean", "number", "string", "array", "object", "function", "function", "function"] {
    throw "typeOf returned unexpected type names";
}
`
	if err := Run(source, "type-of.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestTypeOfBuiltinRequiresExactlyOneArgument(t *testing.T) {
	for _, args := range [][]interface{}{{}, {"a", "b"}} {
		if _, err := typeOfBuiltin(args); err == nil {
			t.Errorf("typeOf(%v) should require exactly one argument", args)
		}
	}
}

func TestRunGeneralPurposeProgram(t *testing.T) {
	output := filepath.Join(t.TempDir(), "result.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";
function sum(values) {
    let total = 0;
    for i in 0..2 {
        total = total + values[i];
    }
    return total;
}
let result = { "sum": sum([2, 3, 5]), "ready": true };
std.fs.writeFile(%q, std.json.encode(result));
`, output)

	if err := Run(source, "example.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"ready":true,"sum":10}` {
		t.Fatalf("got %s", got)
	}
}

func TestVideoIsAnOrdinaryIdentifier(t *testing.T) {
	if err := Run(`let video = 1; video = video + 1;`, "identifier.gts"); err != nil {
		t.Fatalf("video should not be a language feature or reserved keyword: %v", err)
	}
}

func TestLanguageExpressionsFunctionsAndControlFlow(t *testing.T) {
	output := filepath.Join(t.TempDir(), "result.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";
function factorial(n) {
    if n <= 1 { return 1; }
    return n * factorial(n - 1);
}
function findValue() {
    for n in 1..5 {
        if n == 4 { return n; }
    }
    return -1;
}
let product = 2 + 3 * 4;
let logic = false || !false && true;
let orShortCircuit = true || missingName;
let andShortCircuit = false && missingName;
let values = [10, "é", 30];
let person = { age: 20 };
let record = {
    first: values[0],
    count: values.length,
    chars: "éa".length,
    property: person.age,
    indexed: person["age"],
    missing: null,
    unicodeIndex: "éa"[0]
};
let ascending = 0;
for i in 1..3 { ascending = ascending + i; }
let descending = 0;
for i in 3..1 { descending = descending + i; }
let index = 0;
let whileTotal = 0;
while index < 6 {
    index = index + 1;
    if index == 2 { continue; }
    if index == 5 { break; }
    whileTotal = whileTotal + index;
}
let nestedTotal = 0;
for outer in 1..2 {
    for inner in 1..3 {
        if inner == 2 { break; }
        nestedTotal = nestedTotal + 1;
    }
}
let branch = "else";
if false { branch = "if"; }
else if true { branch = "else-if"; }
let result = {
    "product": product,
    "logic": logic,
    "orShortCircuit": orShortCircuit,
    "andShortCircuit": andShortCircuit,
    "factorial": factorial(6),
    "findValue": findValue(),
    "record": record,
    "ascending": ascending,
    "descending": descending,
    "whileTotal": whileTotal,
    "nestedTotal": nestedTotal,
    "branch": branch
};
std.fs.writeFile(%q, std.json.encode(result));
`, output)

	if err := Run(source, "language-features.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"andShortCircuit":false,"ascending":6,"branch":"else-if","descending":6,"factorial":720,"findValue":4,"logic":true,"nestedTotal":2,"orShortCircuit":true,"product":14,"record":{"chars":2,"count":3,"first":10,"indexed":20,"missing":null,"property":20,"unicodeIndex":"é"},"whileTotal":8}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestTemplateStringsAndCompoundAssignments(t *testing.T) {
	output := filepath.Join(t.TempDir(), "features.json")
	tick := "`"
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";
let name = "rei";
let count = 2;
let data = { nested: { value: 8 } };
let message = %shalo ${name}: ${count + data.nested.value}%s;
let nested = %souter ${%sinner ${name}%s}%s;
let objectText = %s${{ value: 7 }.value}%s;
let quoted = %s${"}"}%s;
let escaped = %sliteral \${name} and \\ slash%s;
let number = 2;
number += 3;
number -= 1;
let text = "ge";
text += "ats";
let mixed = 2;
mixed += "x";
let values = [4];
let calls = 0;
function nextIndex() {
    calls += 1;
    return 0;
}
values[nextIndex()] += 6;
data.nested["value"] += 1;
data.nested.value -= 3;
let result = {
    "message": message,
    "nested": nested,
    "objectText": objectText,
    "quoted": quoted,
    "escaped": escaped,
    "number": number,
    "text": text,
    "mixed": mixed,
    "array": values[0],
    "calls": calls,
    "property": data.nested.value
};
std.fs.writeFile(%q, std.json.encode(result));
`, tick, tick, tick, tick, tick, tick, tick, tick, tick, tick, tick, tick, output)

	if err := Run(source, "template.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"array":10,"calls":1,"escaped":"literal ${name} and \\ slash","message":"halo rei: 10","mixed":"2x","nested":"outer inner rei","number":4,"objectText":"7","property":6,"quoted":"}","text":"geats"}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestTemplateStringRejectsMalformedInterpolation(t *testing.T) {
	for _, source := range []string{
		"let value = `${}`;",
		"let value = `${1`;",
		"let value = `unterminated;",
	} {
		if _, err := parseProgram(source, "malformed-template.gts"); err == nil {
			t.Errorf("parseProgram(%q) should fail", source)
		}
	}
}

func TestCompoundAssignmentRejectsInvalidNumericOperands(t *testing.T) {
	if err := Run(`let value = 2; value -= "not a number";`, "compound.gts"); err == nil {
		t.Fatal("expected -= to reject a non-numeric operand")
	}
}

func TestDocumentedScopeAndAssignmentSemantics(t *testing.T) {
	output := filepath.Join(t.TempDir(), "semantics.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";
let visible = 1;
if true {
    let visible = 2;
    let fromBlock = 3;
    if true {
        let fromNestedBlock = 4;
    }
}
let outer = 10;
let shadowed = 7;
function shadowInFunction() {
    let shadowed = 9;
    return shadowed;
}
let localShadow = shadowInFunction();
function updateOuter() {
    outer = 11;
    assignedLocal = 8;
    return assignedLocal;
}
let localResult = updateOuter();
let newGlobal = 5;
let ascending = 0;
for i in 1.8..3.2 {
    ascending = ascending + i;
}
let descending = 0;
for i in 3.2..1.8 {
    descending = descending + i;
}
let negativeFractional = 0;
for i in -1.8..1.8 {
    negativeFractional = negativeFractional + i;
}
std.fs.writeFile(%q, std.json.encode({
    "visible": visible,
    "fromBlock": fromBlock,
    "fromNestedBlock": fromNestedBlock,
    "outer": outer,
    "shadowed": shadowed,
    "localShadow": localShadow,
    "localResult": localResult,
    "newGlobal": newGlobal,
    "ascending": ascending,
    "descending": descending,
    "negativeFractional": negativeFractional,
    "lastRangeValue": i
}));
`, output)

	if err := Run(source, "semantic-contract.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ascending":6,"descending":6,"fromBlock":3,"fromNestedBlock":4,"lastRangeValue":1,"localResult":8,"localShadow":9,"negativeFractional":0,"newGlobal":5,"outer":11,"shadowed":7,"visible":2}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}

	err = Run(`
function createLocal() {
    assignedInsideFunction = 1;
}
createLocal();
assignedInsideFunction;
`, "function-assignment-scope.gts")
	if err == nil || !strings.Contains(err.Error(), `undefined variable "assignedInsideFunction"`) {
		t.Fatalf("function-local assignment leaked to outer scope: %v", err)
	}
}

func TestFunctionArityMismatchReturnsError(t *testing.T) {
	for _, source := range []string{
		`function identity(value) { return value; } identity();`,
		`function identity(value) { return value; } identity(1, 2);`,
	} {
		if err := Run(source, "arity.gts"); err == nil {
			t.Fatalf("expected an arity error for %q", source)
		}
	}
}

func TestForLoopRejectsNonFiniteAndOutOfRangeBounds(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name:   "nan",
			source: `import std from "std:math"; for i in std.math.sqrt(-1)..1 { break; }`,
		},
		{
			name:   "infinity",
			source: `let value = 999999999` + strings.Repeat(" * 999999999", 40) + `; for i in value..1 { break; }`,
		},
		{
			name:   "finite but outside integer range",
			source: `for i in 99999999999999999999..99999999999999999999 { break; }`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Run(test.source, "unsafe-range.gts")
			if err == nil || !strings.Contains(err.Error(), "supported integer range") {
				t.Fatalf("got %v, want finite integer-range diagnostic", err)
			}
		})
	}
}

func TestFloatToIntegerConversionBounds(t *testing.T) {
	minInt := -int(^uint(0)>>1) - 1
	if got, ok := finiteIntFromFloat(float64(minInt)); !ok || got != minInt {
		t.Fatalf("minimum int conversion = %d, %t; want %d, true", got, ok, minInt)
	}
	upperLimit := -float64(minInt)
	lowerOutside := math.Nextafter(-upperLimit, math.Inf(-1))
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), upperLimit, lowerOutside, 1e100} {
		if got, ok := finiteIntFromFloat(value); ok {
			t.Errorf("finiteIntFromFloat(%v) = %d, true; want false", value, got)
		}
	}
	if _, ok := exactIntFromFloat(1.5); ok {
		t.Fatal("exact integer conversion accepted a fractional number")
	}
}

func TestNonFiniteIndexesAreSafe(t *testing.T) {
	values := []interface{}{"first"}
	for _, index := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e100} {
		if got := indexValue(values, index); got != nil {
			t.Errorf("indexValue with %v = %#v, want null", index, got)
		}
		if _, err := arrayAssignmentIndex(index, len(values)); err == nil {
			t.Errorf("array assignment index %v should be rejected", index)
		}
	}
}

func TestThrownErrorRejectsUnrepresentableSourceCoordinates(t *testing.T) {
	fallback := SourcePosition{Filename: "fallback.gts", Line: 4, Column: 2}
	value := map[string]interface{}{
		"message": "custom",
		"code":    "E3001",
		"line":    math.Inf(1),
		"column":  1e100,
		"stack": []interface{}{
			map[string]interface{}{
				"function": "customFrame",
				"file":     "custom.gts",
				"line":     math.NaN(),
				"column":   math.Inf(-1),
			},
		},
	}
	diagnostic, ok := thrownValueError(value, fallback).(*DiagnosticError)
	if !ok {
		t.Fatal("expected a structured diagnostic")
	}
	if diagnostic.Position != fallback {
		t.Fatalf("unrepresentable source coordinates replaced fallback: %#v", diagnostic.Position)
	}
	if len(diagnostic.Stack) != 1 || diagnostic.Stack[0].CallSite.Line != 0 {
		t.Fatalf("unrepresentable stack coordinates were accepted: %#v", diagnostic.Stack)
	}
}

func TestInvalidNumericOperandsReturnErrors(t *testing.T) {
	for _, source := range []string{
		`let result = "text" - 1;`,
		`let result = 1 < "2";`,
		`for i in "not-a-number"..2 { print(i); }`,
		`let result = missingName;`,
		`let result = 1 / 0;`,
	} {
		if err := Run(source, "invalid-number.gts"); err == nil {
			t.Errorf("expected a numeric type error for %q", source)
		}
		if err := Run(`import std from "std:math"; let result = std.math.sqrt("not-a-number");`, "invalid-number.gts"); err == nil {
			t.Fatal("expected sqrt to reject nonnumeric input")
		}
	}
}

func TestRunErrorsIncludeSourceFilename(t *testing.T) {
	for _, source := range []string{
		`let value = 1; @`,
		`let value = missingName;`,
	} {
		err := Run(source, "source.gts")
		if err == nil || !strings.Contains(err.Error(), "source.gts:") {
			t.Errorf("expected filename in source error, got %v", err)
		}
	}
}

func TestStringOrderingAndInvalidIndexes(t *testing.T) {
	output := filepath.Join(t.TempDir(), "result.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";
let values = ["first", "second"];
let result = {
    "ordered": "alpha" < "beta",
    "badIndex": values["not-a-number"],
    "fractionalIndex": values[0.5]
};
std.fs.writeFile(%q, std.json.encode(result));
`, output)
	if err := Run(source, "string-and-index.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"badIndex":null,"fractionalIndex":null,"ordered":true}` {
		t.Fatalf("unexpected result: %s", got)
	}
}

func TestArrayAndObjectMutation(t *testing.T) {
	output := filepath.Join(t.TempDir(), "mutations.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";
let values = [1, 2, 3];
let alias = values;
values[1] = 20;
let person = {
    user: {
        name: "rei",
        tags: ["first", "second"]
    }
};
let target = { value: "old" };
let targetAlias = target;
function replaceTarget() {
    target = { value: "new" };
    return "assigned";
}
target.value = replaceTarget();
person.user.name = "hana";
person.user.tags[0] = "geats";
person.user["id"] = 7;
person["active"] = true;
function update(record) {
    record.user.tags[1] = "updated";
    record.version = 2;
}
update(person);
std.fs.writeFile(%q, std.json.encode({
    "values": values,
    "alias": alias,
    "person": person,
    "target": target,
    "targetAlias": targetAlias
}));
`, output)
	if err := Run(source, "collection-mutation.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"alias":[1,20,3],"person":{"active":true,"user":{"id":7,"name":"hana","tags":["geats","updated"]},"version":2},"target":{"value":"new"},"targetAlias":{"value":"assigned"},"values":[1,20,3]}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestCollectionMutationRejectsInvalidTargetsAndIndexes(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{"array index at length", `let values = [1]; values[1] = 2;`},
		{"negative array index", `let values = [1]; values[-1] = 2;`},
		{"fractional array index", `let values = [1]; values[0.5] = 2;`},
		{"non-numeric array index", `let values = [1]; values["0"] = 2;`},
		{"empty array index", `let values = []; values[0] = 2;`},
		{"missing nested object", `let value = {}; value.child.name = "x";`},
		{"property on scalar", `let value = 1; value.name = "x";`},
		{"index on scalar", `let value = 1; value[0] = "x";`},
		{"call expression target", `function value() { return [1]; } value()[0] = 2;`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := Run(test.source, "invalid-mutation.gts"); err == nil {
				t.Fatal("expected invalid mutation to return an error")
			}
		})
	}
}

func TestModuloByZero(t *testing.T) {
	env := NewEnv(nil)
	got, err := evalBinary(BinaryExpr{Left: LiteralExpr{Value: 10.0}, Op: TokenPercent, Right: LiteralExpr{Value: 0.0}}, env)
	if err == nil || got != nil {
		t.Fatalf("got %#v, err=%v", got, err)
	}
}
