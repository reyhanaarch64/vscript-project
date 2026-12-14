package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathBasename(t *testing.T) {
	output := filepath.Join(t.TempDir(), "basename.json")
	trailingSeparator := "nested" + string(filepath.Separator)
	source := fmt.Sprintf(`
import std from "std:path";
import std from "std:fs";
import std from "std:json";
std.fs.writeFile(%q, std.json.encode([
	std.path.basename(%q),
	std.path.basename(%q),
	std.path.basename(""),
	std.path.basename(%q)
]));
`, output, filepath.Join("nested", "tool.gts"), trailingSeparator, string(filepath.Separator))
	if err := Run(source, "path-basename-test.gts"); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`["tool.gts","nested",".",%q]`, string(filepath.Separator))
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestPathBasenameRejectsInvalidArguments(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{name: "missing argument", source: `import std from "std:path"; std.path.basename();`},
		{name: "extra argument", source: `import std from "std:path"; std.path.basename("tool.gts", "extra");`},
		{name: "non-string argument", source: `import std from "std:path"; std.path.basename(1);`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := Run(test.source, "path-basename-error.gts")
			if err == nil {
				t.Fatal("expected std.path.basename argument error")
			}
			if !strings.Contains(err.Error(), "path-basename-error.gts:") {
				t.Fatalf("error lacks source location: %v", err)
			}
		})
	}
}
