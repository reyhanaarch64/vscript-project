package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestArrayAndObjectIteration(t *testing.T) {
	output := filepath.Join(t.TempDir(), "iteration.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";

let values = [10, 20, 30];
let items = [];
for item in values {
    push(items, item);
}
let singleValue = null;
for item in [7] {
    singleValue = item;
}

let indexed = [];
for index, item in values {
    push(indexed, {"index": index, "value": item});
    if index == 0 {
        values[1] = 99;
        push(values, 40);
    }
}
let lastIndexedItem = item;

let selected = [];
for index, item in values {
    if index == 1 { continue; }
    if index == 3 { break; }
    push(selected, item);
}

let nestedTotal = 0;
for row in [[1, 2], [3]] {
    for item in row {
        nestedTotal = nestedTotal + item;
    }
}

let emptyIterations = 0;
for item in [] {
    emptyIterations = emptyIterations + 1;
}
let emptyObjectIterations = 0;
for key, value in {} {
    emptyObjectIterations = emptyObjectIterations + 1;
}

let record = {"z": 3, "a": 1, "m": 2};
let entries = [];
for key, value in record {
    push(entries, {"key": key, "value": value});
    if key == "a" {
        record["m"] = 99;
        record["x"] = 4;
    }
}

std.fs.writeFile(%q, std.json.encode({
    "items": items,
    "indexed": indexed,
    "selected": selected,
    "nestedTotal": nestedTotal,
    "emptyIterations": emptyIterations,
    "emptyObjectIterations": emptyObjectIterations,
    "singleValue": singleValue,
    "entries": entries,
    "lastIndex": index,
    "lastItem": lastIndexedItem,
    "lastObjectKey": key,
    "lastObjectValue": value
}));
`, output)

	if err := Run(source, "iteration.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"emptyIterations":0,"emptyObjectIterations":0,"entries":[{"key":"a","value":1},{"key":"m","value":2},{"key":"z","value":3}],"indexed":[{"index":0,"value":10},{"index":1,"value":20},{"index":2,"value":30}],"items":[10,20,30],"lastIndex":3,"lastItem":30,"lastObjectKey":"z","lastObjectValue":3,"nestedTotal":6,"selected":[10,30],"singleValue":7}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestCollectionIterationRejectsUnsupportedValues(t *testing.T) {
	for _, source := range []string{
		`for item in 1 {}`,
		`for item in "text" {}`,
		`for key, value in null {}`,
		`for key in {"a": 1} {}`,
	} {
		if err := Run(source, "invalid-iteration.gts"); err == nil {
			t.Errorf("expected iteration error for %q", source)
		}
	}
}
