package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnonymousFunctionsClosuresDefaultsAndEmptyReturn(t *testing.T) {
	output := filepath.Join(t.TempDir(), "functions.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";

let captured = 10;
let update = function(amount = 1) {
    captured = captured + amount;
    return captured;
};
let first = update();
let second = update(5);

function defaultValue() { return "generated"; }
function describe(name, prefix = "hello ", suffix = name) {
    return prefix + suffix;
}
function makeDefaultCounter() {
    let count = 0;
    function next() {
        count = count + 1;
        return count;
    }
    return next;
}
function apply(value, transform = function(item) { return item * 2; }) {
    return transform(value);
}
function empty() { return; }
let identity = function(value = defaultValue()) { return value; };
let counter = makeDefaultCounter();
let incrementingDefault = function(value = counter()) { return value; };

std.fs.writeFile(%q, std.json.encode({
    "first": first,
    "second": second,
    "captured": captured,
    "defaultSuffix": describe("geats"),
    "explicitSuffix": describe("geats", "hi ", "!"),
    "defaultCanUseEarlierParameter": (function(a, b = a + 1) { return b; })(4),
    "defaultFunctionValue": identity(),
    "explicitNullOverridesDefault": identity(null),
    "defaultIsEvaluatedPerCall": [incrementingDefault(), incrementingDefault()],
    "callback": apply(6),
    "passedLambda": apply(6, function(item) { return item + 3; }),
    "directLambdaCall": (function(item) { return item * 3; })(4),
    "emptyNamedReturn": empty(),
    "emptyLambdaReturn": (function() { return; })()
}));
`, output)

	if err := Run(source, "function-expressions.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"callback":12,"captured":16,"defaultCanUseEarlierParameter":5,"defaultFunctionValue":"generated","defaultIsEvaluatedPerCall":[1,2],"defaultSuffix":"hello geats","directLambdaCall":12,"emptyLambdaReturn":null,"emptyNamedReturn":null,"explicitNullOverridesDefault":null,"explicitSuffix":"hi !","first":11,"passedLambda":9,"second":16}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestFunctionDefaultsEnforceArityAndOrder(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name:   "missing required argument",
			source: `function f(a, b = 2) { return a; } f();`,
			want:   "expects between 1 and 2",
		},
		{
			name:   "too many arguments",
			source: `function f(a = 1) { return a; } f(1, 2);`,
			want:   "expects between 0 and 1",
		},
		{
			name:   "default expression error has source",
			source: `function f(a = missing) { return a; } f();`,
			want:   `undefined variable "missing"`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Run(test.source, "function-arity.gts")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got %v, want error containing %q", err, test.want)
			}
			if !strings.Contains(err.Error(), "function-arity.gts:") {
				t.Fatalf("error lacks source location: %v", err)
			}
		})
	}
}

func TestFunctionDefaultCanCaptureClosure(t *testing.T) {
	err := Run(`
function factory() {
    let captured = 7;
    return function(value = captured) { return value; };
}
let fn = factory();
if fn() != 7 { throw "default did not capture closure"; }
`, "default-closure.gts")
	if err != nil {
		t.Fatal(err)
	}
}
