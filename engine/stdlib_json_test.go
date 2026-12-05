package engine

import (
	"strings"
	"testing"
)

func TestJSONDecodeSupportsAllJSONValuesAndRoundTrips(t *testing.T) {
	source := `
import std from "std:json";

let original = {
    "number": 12.5,
    "text": "line\nquote\" café",
    "nested": [null, true, false, 42, 1.5, {"name": "雪"}]
};
let roundTrip = std.json.decode(std.json.encode(original));
if roundTrip != original {
    throw "JSON round trip changed the value";
}

let explicit = std.json.decode("{\"array\":[null,true,false,42,1.5,\"héllo\"]}");
if explicit.array != [null, true, false, 42, 1.5, "héllo"] {
    throw "JSON array values were decoded incorrectly";
}
if std.json.decode("null") != null {
    throw "JSON null was decoded incorrectly";
}
if std.json.decode("true") != true || std.json.decode("false") != false {
    throw "JSON booleans were decoded incorrectly";
}
if std.json.decode("42.5") != 42.5 {
    throw "JSON number was not decoded as a number";
}
if std.json.decode(std.json.encode("unicode 雪")) != "unicode 雪" {
    throw "JSON string or Unicode was decoded incorrectly";
}
if std.json.decode("[1, 2]") != [1, 2] {
    throw "JSON root array was decoded incorrectly";
}
if std.json.decode("{\"ok\":true}") != {"ok": true} {
    throw "JSON root object was decoded incorrectly";
}
`
	if err := Run(source, "json-decode.gts"); err != nil {
		t.Fatal(err)
	}
}

func TestJSONDecodeReportsInvalidInputAndRejectsBadArguments(t *testing.T) {
	tests := []struct {
		name        string
		source      string
		wantMessage string
	}{
		{
			name:        "invalid JSON includes byte offset",
			source:      `import std from "std:json"; std.json.decode("{");`,
			wantMessage: "invalid JSON at byte",
		},
		{
			name:        "number outside runtime range includes byte offset",
			source:      `import std from "std:json"; std.json.decode("1e1000");`,
			wantMessage: "cannot be represented at byte",
		},
		{
			name:        "non-string input",
			source:      `import std from "std:json"; std.json.decode(1);`,
			wantMessage: "argument must be a string",
		},
		{
			name:        "extra arguments",
			source:      `import std from "std:json"; std.json.decode("null", "extra");`,
			wantMessage: "requires exactly 1 argument",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Run(test.source, "json-decode-error.gts")
			if err == nil || !strings.Contains(err.Error(), test.wantMessage) {
				t.Fatalf("got %v, want error containing %q", err, test.wantMessage)
			}
			if !strings.Contains(err.Error(), "json-decode-error.gts:") {
				t.Fatalf("error lacks source location: %v", err)
			}
		})
	}
}
