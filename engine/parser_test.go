package engine

import "testing"

func TestElseIfParsesAsNestedIf(t *testing.T) {
	source := `
let x = 2;
if x == 1 { print("one"); }
else if x == 2 { print("two"); }
else { print("other"); }
`
	tokens, err := NewLexer(source).Lex()
	if err != nil {
		t.Fatal(err)
	}
	program, err := NewParser(tokens).Parse()
	if err != nil {
		t.Fatal(err)
	}
	if len(program.Statements) != 2 {
		t.Fatalf("got %d statements", len(program.Statements))
	}
	outerStatement, _ := sourcePositionOfStmt(program.Statements[1])
	outer, ok := outerStatement.(IfStmt)
	if !ok || outer.Else == nil || len(outer.Else.Statements) != 1 {
		t.Fatal("else-if tidak diparse sebagai nested if")
	}
	nestedStatement, _ := sourcePositionOfStmt(outer.Else.Statements[0])
	if _, ok := nestedStatement.(IfStmt); !ok {
		t.Fatal("nested statement bukan IfStmt")
	}
}

func TestInvalidNumberFailsParsing(t *testing.T) {
	source := `let x = 1.2.3;`
	tokens, err := NewLexer(source).Lex()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewParser(tokens).Parse(); err == nil {
		t.Fatal("angka malformed seharusnya menghasilkan error")
	}
}

func TestForLoopParsesRangesAndCollectionBindings(t *testing.T) {
	program, err := parseProgram(`
for i in 1..3 {}
for item in items {}
for index, item in items {}
for key, value in object {}
`, "iteration.gts")
	if err != nil {
		t.Fatal(err)
	}
	if len(program.Statements) != 4 {
		t.Fatalf("got %d statements, want 4", len(program.Statements))
	}
	tests := []struct {
		name      string
		valueName string
		isRange   bool
	}{
		{name: "i", isRange: true},
		{name: "item"},
		{name: "index", valueName: "item"},
		{name: "key", valueName: "value"},
	}
	for index, test := range tests {
		stmt, _ := sourcePositionOfStmt(program.Statements[index])
		loop, ok := stmt.(ForStmt)
		if !ok {
			t.Fatalf("statement %d has type %T, want ForStmt", index, stmt)
		}
		if loop.Name != test.name || loop.ValueName != test.valueName {
			t.Errorf("statement %d bindings = (%q, %q), want (%q, %q)",
				index, loop.Name, loop.ValueName, test.name, test.valueName)
		}
		if test.isRange && (loop.Start == nil || loop.End == nil || loop.Iterable != nil) {
			t.Errorf("statement %d did not parse as range loop: %#v", index, loop)
		}
		if !test.isRange && (loop.Iterable == nil || loop.Start != nil || loop.End != nil) {
			t.Errorf("statement %d did not parse as collection loop: %#v", index, loop)
		}
	}
}

func TestForLoopRejectsInvalidBindings(t *testing.T) {
	for _, source := range []string{
		`for index, index in items {}`,
		`for index, item in 1..3 {}`,
	} {
		if _, err := parseProgram(source, "invalid-iteration.gts"); err == nil {
			t.Errorf("expected invalid loop bindings to fail parsing: %s", source)
		}
	}
}
