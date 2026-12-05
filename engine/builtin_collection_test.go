package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCollectionBuiltinsMutateAndReadArrays(t *testing.T) {
	output := filepath.Join(t.TempDir(), "collections.json")
	source := fmt.Sprintf(`
import std from "std:fs";
import std from "std:json";
let items = [1, 2];
let alias = items;
let pushedLength = push(items, 3);
function pushThroughAlias(items) {
    push(items, 4);
}
pushThroughAlias(alias);
let popped = pop(items);
let sub = slice(items, -2, -1);
sub[0] = 20;
let clamped = slice(items, -100, 100);
let reversed = slice(items, 2, 1);
let emptyPop = pop([]);
let object = { "z": 3, "a": 1, "m": 2 };
let recursive = [];
push(recursive, recursive);
std.fs.writeFile(%q, std.json.encode({
    "arrayContents": items,
    "aliasLength": alias.length,
    "pushedLength": pushedLength,
    "popped": popped,
    "emptyPopIsNull": emptyPop == null,
    "slice": sub,
    "clampedSlice": clamped,
    "reversedSlice": reversed,
    "sliceDidNotMutateSource": items[1] == 2,
    "containsDeepValue": contains([{ "nested": [1, 2] }], { "nested": [1, 2] }),
    "containsMissing": contains(items, 99),
    "joined": join(items, "|"),
    "defaultJoined": join(["a", "b"]),
    "nestedJoin": join([[1, 2], [3]], ";"),
    "recursiveJoin": join(recursive),
    "keys": keys(object),
    "objectValues": values(object),
    "hasExistingKey": hasKey(object, "m"),
    "hasMissingKey": hasKey(object, "missing")
}));
`, output)
	if err := Run(source, "collections.gts"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"aliasLength":3,"arrayContents":[1,2,3],"clampedSlice":[1,2,3],"containsDeepValue":true,"containsMissing":false,"defaultJoined":"a,b","emptyPopIsNull":true,"hasExistingKey":true,"hasMissingKey":false,"joined":"1|2|3","keys":["a","m","z"],"nestedJoin":"[1 2];[3]","objectValues":[1,2,3],"popped":4,"pushedLength":3,"recursiveJoin":"[[...]]","reversedSlice":[],"slice":[20],"sliceDidNotMutateSource":true}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestCollectionBuiltinsRejectInvalidInputs(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{"push wrong type", `push(1, 2);`},
		{"push wrong arity", `push([]);`},
		{"pop wrong type", `pop({});`},
		{"contains wrong type", `contains({}, 1);`},
		{"join wrong type", `join(1);`},
		{"slice wrong type", `slice({}, 0);`},
		{"slice fractional index", `slice([1, 2], 0.5);`},
		{"slice nonnumeric index", `slice([1, 2], "0");`},
		{"keys wrong type", `keys([]);`},
		{"values wrong type", `values(null);`},
		{"hasKey wrong type", `hasKey([], "key");`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := Run(test.source, "invalid-collection-builtin.gts"); err == nil {
				t.Fatal("expected invalid collection builtin call to fail")
			}
		})
	}
}
