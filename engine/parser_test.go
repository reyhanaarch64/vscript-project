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
