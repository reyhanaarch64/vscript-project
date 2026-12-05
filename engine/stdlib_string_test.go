package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStringUtilitiesUseUnicodeCodePoints(t *testing.T) {
	output := filepath.Join(t.TempDir(), "strings.json")
	source := fmt.Sprintf(`
import std from "std:string";
import std from "std:fs";
import std from "std:json";

let text = "  Héllo, 雪!  ";
let result = {
    "contains": std.string.contains(text, "llo"),
    "emptyContains": std.string.contains("", ""),
    "startsWith": std.string.startsWith(text, "  H"),
    "endsWith": std.string.endsWith(text, "!  "),
    "split": std.string.split("a,b,,c", ","),
    "splitCodePoints": std.string.split("é雪", ""),
    "splitEmpty": std.string.split("", ""),
    "trim": std.string.trim(text),
    "replace": std.string.replace("one one", "one", "two"),
    "lower": std.string.lower("ÄBC"),
    "upper": std.string.upper("äbc"),
    "substring": std.string.substring("aé雪z", 1, 3),
    "substringNegative": std.string.substring("aé雪z", -3, -1),
    "substringClamped": std.string.substring("aé雪z", -99, 99),
    "substringAtEnd": std.string.substring("aé雪z", 4),
    "substringReversed": std.string.substring("aé雪z", 3, 1),
    "codePointLength": "é🙂".length
};
std.fs.writeFile(%q, std.json.encode(result));
`, output)

	if err := Run(source, "string-utilities.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"codePointLength":3,"contains":true,"emptyContains":true,"endsWith":true,"lower":"äbc","replace":"two two","split":["a","b","","c"],"splitCodePoints":["é","雪"],"splitEmpty":[],"startsWith":true,"substring":"é雪","substringAtEnd":"","substringClamped":"aé雪z","substringNegative":"é雪","substringReversed":"","trim":"Héllo, 雪!","upper":"ÄBC"}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestStringUtilitiesRejectInvalidArguments(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{name: "unknown module", source: `import std from "std:string"; std.string.missing("x");`},
		{name: "wrong type", source: `import std from "std:string"; std.string.trim(1);`},
		{name: "wrong arity", source: `import std from "std:string"; std.string.replace("a", "a");`},
		{name: "fractional substring index", source: `import std from "std:string"; std.string.substring("abc", 1.5);`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Run(test.source, "string-error.gts")
			if err == nil {
				t.Fatal("expected string API error")
			}
			if !strings.Contains(err.Error(), "string-error.gts:") {
				t.Fatalf("error lacks source location: %v", err)
			}
		})
	}
}
