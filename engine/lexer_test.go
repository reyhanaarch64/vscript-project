package engine

import (
	"strings"
	"testing"
)

func TestLexerOperatorsStringsAndComments(t *testing.T) {
	source := "let value = .5 + 2.0; // comment\nif value >= 1 && value != 3 || false { print(\"a\\n\\t\\\\\\\"\"); }"
	tokens, err := NewLexer(source).Lex()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, token := range tokens {
		got = append(got, token.Text)
	}
	want := []string{
		"let", "value", "=", ".5", "+", "2.0", ";",
		"if", "value", ">=", "1", "&&", "value", "!=", "3", "||", "false",
		"{", "print", "(", "a\n\t\\\"", ")", ";", "}", "",
	}
	if len(got) != len(want) {
		t.Fatalf("got tokens %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("token %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestLexerRejectsInvalidOperatorsAndUnterminatedStrings(t *testing.T) {
	for _, source := range []string{"&", "|", "@", `"unfinished`} {
		if _, err := NewLexer(source).Lex(); err == nil {
			t.Errorf("expected lexer error for %q", source)
		}
	}
	tokens, err := NewLexer("a\n  @").Lex()
	if tokens != nil || err == nil || !strings.Contains(err.Error(), "line 2, column 3") {
		t.Fatalf("expected positioned lexer error, got tokens=%v err=%v", tokens, err)
	}
}
