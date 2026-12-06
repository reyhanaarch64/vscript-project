package engine

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type Lexer struct {
	source   []rune
	pos      int
	line     int
	col      int
	filename string
}

func NewLexer(source string) *Lexer {
	return &Lexer{source: []rune(source), line: 1, col: 1}
}

func newLexer(source, filename string) *Lexer {
	return &Lexer{source: []rune(source), line: 1, col: 1, filename: filename}
}

func newLexerAt(source, filename string, line, column int) *Lexer {
	return &Lexer{source: []rune(source), line: line, col: column, filename: filename}
}

func (l *Lexer) Lex() ([]Token, error) {
	tokens := make([]Token, 0, 256)
	for {
		tok, err := l.next()
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
		if tok.Kind == TokenEOF {
			return tokens, nil
		}
	}
}

func (l *Lexer) next() (Token, error) {
	for l.pos < len(l.source) {
		r := l.source[l.pos]
		if unicode.IsSpace(r) {
			l.advance()
			continue
		}
		if r == '/' && l.peek(1) == '/' {
			for l.pos < len(l.source) && l.source[l.pos] != '\n' {
				l.advance()
			}
			continue
		}
		break
	}

	if l.pos >= len(l.source) {
		return Token{Kind: TokenEOF, Line: l.line, Col: l.col}, nil
	}

	startLine, startCol := l.line, l.col
	r := l.source[l.pos]

	if unicode.IsLetter(r) || r == '_' {
		start := l.pos
		for l.pos < len(l.source) && (unicode.IsLetter(l.source[l.pos]) || unicode.IsDigit(l.source[l.pos]) || l.source[l.pos] == '_') {
			l.advance()
		}
		return Token{Kind: TokenIdent, Text: string(l.source[start:l.pos]), Line: startLine, Col: startCol}, nil
	}

	if unicode.IsDigit(r) || (r == '.' && unicode.IsDigit(l.peek(1)) && (l.pos == 0 || !unicode.IsDigit(l.source[l.pos-1]))) {
		start := l.pos
		dots := 0
		for l.pos < len(l.source) {
			c := l.source[l.pos]
			if unicode.IsDigit(c) {
				l.advance()
				continue
			}
			if c == '.' {
				if l.peek(1) == '.' {
					break
				}
				if dots > 0 {
					break
				}
				dots++
				l.advance()
				continue
			}
			break
		}
		if l.pos < len(l.source) && l.source[l.pos] == '.' && l.peek(1) == '.' {
			return Token{Kind: TokenNumber, Text: string(l.source[start:l.pos]), Line: startLine, Col: startCol}, nil
		}
		return Token{Kind: TokenNumber, Text: string(l.source[start:l.pos]), Line: startLine, Col: startCol}, nil
	}

	if r == '"' {
		l.advance()
		var b strings.Builder
		for l.pos < len(l.source) {
			c := l.source[l.pos]
			if c == '"' {
				l.advance()
				return Token{Kind: TokenString, Text: b.String(), Line: startLine, Col: startCol}, nil
			}
			if c == '\\' {
				l.advance()
				if l.pos >= len(l.source) {
					return Token{}, diagnosticAt(l.position(startLine, startCol), "lexical error", "unterminated string literal")
				}
				esc := l.source[l.pos]
				l.advance()
				switch esc {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case '\\':
					b.WriteByte('\\')
				case '"':
					b.WriteByte('"')
				default:
					b.WriteRune(esc)
				}
				continue
			}
			b.WriteRune(c)
			l.advance()
		}
		return Token{}, diagnosticAt(l.position(startLine, startCol), "lexical error", "unterminated string literal")
	}

	if r == '`' {
		end, ok := templateLiteralEnd(l.source, l.pos)
		if !ok {
			return Token{}, diagnosticAt(l.position(startLine, startCol), "lexical error", "unterminated template string or interpolation")
		}
		text := string(l.source[l.pos+1 : end])
		for l.pos <= end {
			l.advance()
		}
		return Token{Kind: TokenTemplateString, Text: text, Line: startLine, Col: startCol}, nil
	}

	pairs := map[rune]struct {
		one TokenKind
		two TokenKind
		ch2 rune
	}{
		'+': {one: TokenPlus, two: TokenPlusEqual, ch2: '='}, '-': {one: TokenMinus, two: TokenMinusEqual, ch2: '='},
		'*': {one: TokenStar}, '/': {one: TokenSlash}, '%': {one: TokenPercent},
		'=': {one: TokenEqual, two: TokenEqualEqual, ch2: '='},
		'!': {one: TokenBang, two: TokenBangEqual, ch2: '='},
		'&': {one: TokenAndAnd, two: TokenAndAnd, ch2: '&'},
		'|': {one: TokenOrOr, two: TokenOrOr, ch2: '|'},
		'<': {one: TokenLess, two: TokenLessEqual, ch2: '='},
		'>': {one: TokenGreater, two: TokenGreaterEqual, ch2: '='},
		'(': {one: TokenLeftParen}, ')': {one: TokenRightParen}, '{': {one: TokenLeftBrace}, '}': {one: TokenRightBrace},
		'[': {one: TokenLeftBracket}, ']': {one: TokenRightBracket}, ',': {one: TokenComma}, ';': {one: TokenSemicolon},
		'.': {one: TokenDot}, ':': {one: TokenColon},
	}

	if r == '.' && l.peek(1) == '.' {
		l.advance()
		l.advance()
		return Token{Kind: TokenRange, Text: "..", Line: startLine, Col: startCol}, nil
	}

	if p, ok := pairs[r]; ok {
		l.advance()
		if p.two != 0 && l.pos < len(l.source) && l.source[l.pos] == p.ch2 {
			l.advance()
			return Token{Kind: p.two, Text: string(r) + string(p.ch2), Line: startLine, Col: startCol}, nil
		}
		if r == '&' || r == '|' {
			return Token{}, diagnosticAt(l.position(startLine, startCol), "lexical error", fmt.Sprintf("unexpected %q; use %q", r, string(r)+string(r)))
		}
		return Token{Kind: p.one, Text: string(r), Line: startLine, Col: startCol}, nil
	}

	return Token{}, diagnosticAt(l.position(startLine, startCol), "lexical error", fmt.Sprintf("unexpected character %q", r))
}

func templateLiteralEnd(source []rune, opening int) (int, bool) {
	for index := opening + 1; index < len(source); {
		switch {
		case source[index] == '\\':
			index += 2
		case source[index] == '`':
			return index, true
		case source[index] == '$' && index+1 < len(source) && source[index+1] == '{':
			end, ok := templateInterpolationEnd(source, index+2)
			if !ok {
				return 0, false
			}
			index = end + 1
		default:
			index++
		}
	}
	return 0, false
}

func templateInterpolationEnd(source []rune, start int) (int, bool) {
	depth := 0
	inString, escaped, inComment := false, false, false
	for index := start; index < len(source); index++ {
		current := source[index]
		if inComment {
			if current == '\n' {
				inComment = false
			}
			continue
		}
		if inString {
			if escaped {
				escaped = false
			} else if current == '\\' {
				escaped = true
			} else if current == '"' {
				inString = false
			}
			continue
		}
		switch {
		case current == '/' && index+1 < len(source) && source[index+1] == '/':
			inComment = true
			index++
		case current == '"':
			inString = true
		case current == '`':
			end, ok := templateLiteralEnd(source, index)
			if !ok {
				return 0, false
			}
			index = end
		case current == '{':
			depth++
		case current == '}':
			if depth == 0 {
				return index, true
			}
			depth--
		}
	}
	return 0, false
}

func (l *Lexer) position(line, column int) SourcePosition {
	return SourcePosition{Filename: l.filename, Line: line, Column: column}
}

func (l *Lexer) peek(n int) rune {
	idx := l.pos + n
	if idx >= len(l.source) {
		return 0
	}
	return l.source[idx]
}

func (l *Lexer) advance() {
	if l.pos >= len(l.source) {
		return
	}
	if l.source[l.pos] == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	l.pos++
}

func parseNumber(text string) (float64, error) {
	return strconv.ParseFloat(text, 64)
}
