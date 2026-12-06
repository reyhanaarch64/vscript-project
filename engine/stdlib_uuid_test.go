package engine

import (
	"strings"
	"testing"
)

func TestUUIDModuleGeneratesRandomVersionFourUUIDs(t *testing.T) {
	if err := RunTest(`
import std from "std:uuid";
import std from "std:regex";
let first = std.uuid.generate();
let second = std.uuid.generate();
assert(std.regex.match(first, "^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$"));
assert(first != second);
`, "uuid_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestUUIDModuleRejectsArguments(t *testing.T) {
	if err := Run(`import std from "std:uuid"; std.uuid.generate("ignored");`, "uuid-invalid.gts"); err == nil {
		t.Fatal("expected UUID generator to reject arguments")
	}
}

func TestRegexModuleMatchesAndReplacesAll(t *testing.T) {
	if err := RunTest(`
import std from "std:regex";
assert(std.regex.match("geats42", "^[a-z]+[0-9]+$"));
assert(!std.regex.match("geats", "[0-9]+"));
assert(std.regex.replace("a1 b2", "[0-9]", "x") == "ax bx");
assert(std.regex.replace("geats", "(ge)(ats)", "$2-$1") == "ats-ge");
`, "regex_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestRegexModuleRejectsInvalidInputs(t *testing.T) {
	for _, source := range []string{
		`import std from "std:regex"; std.regex.match("x", "[");`,
		`import std from "std:regex"; std.regex.replace("x", "x", 1);`,
		`import std from "std:regex"; std.regex.match("x");`,
	} {
		if err := Run(source, "regex-invalid.gts"); err == nil {
			t.Errorf("Run(%q) should fail", source)
		}
	}
}

func TestBase64ModuleEncodesAndDecodes(t *testing.T) {
	if err := RunTest(`
import std from "std:base64";
assert(std.base64.encode("hello, 世界") == "aGVsbG8sIOS4lueVjA==");
assert(std.base64.decode("aGVsbG8sIOS4lueVjA==") == "hello, 世界");
`, "base64_test.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestBase64ModuleRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		source string
		want   string
	}{
		{`import std from "std:base64"; std.base64.decode("%%%");`, "invalid Base64"},
		{`import std from "std:base64"; std.base64.decode("YR==");`, "invalid Base64"},
		{`import std from "std:base64"; std.base64.decode(1);`, "argument must be a string"},
	}
	for _, test := range tests {
		err := Run(test.source, "base64.gts")
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("Run(%q) = %v, want error containing %q", test.source, err, test.want)
		}
	}
}
