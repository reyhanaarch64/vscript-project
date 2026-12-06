package engine

import (
	"fmt"
	"strings"
)

type Parser struct {
	tokens   []Token
	pos      int
	filename string
}

func NewParser(tokens []Token) *Parser { return &Parser{tokens: tokens} }

func newParser(tokens []Token, filename string) *Parser {
	return &Parser{tokens: tokens, filename: filename}
}

func (p *Parser) Parse() (*Program, error) {
	program := &Program{}
	for !p.check(TokenEOF) {
		stmt, err := p.statement()
		if err != nil {
			return nil, err
		}
		program.Statements = append(program.Statements, stmt)
	}
	return program, nil
}

func (p *Parser) statement() (stmt Stmt, err error) {
	start := p.peek()
	defer func() {
		if err == nil && stmt != nil {
			stmt = LocatedStmt{Statement: stmt, Position: p.sourcePosition(start)}
		}
	}()
	if p.matchIdent("import") {
		return p.importStmt()
	}
	if p.matchIdent("export") {
		return p.exportStmt()
	}
	if p.matchIdent("let") {
		return p.letStmt()
	}
	if p.matchIdent("function") {
		return p.functionStmt()
	}
	if p.matchIdent("if") {
		return p.ifStmt()
	}
	if p.matchIdent("for") {
		return p.forStmt()
	}
	if p.matchIdent("while") {
		return p.whileStmt()
	}
	if p.matchIdent("break") {
		p.optional(TokenSemicolon)
		return BreakStmt{}, nil
	}
	if p.matchIdent("continue") {
		p.optional(TokenSemicolon)
		return ContinueStmt{}, nil
	}
	if p.matchIdent("throw") {
		value, err := p.expression()
		if err != nil {
			return nil, err
		}
		p.optional(TokenSemicolon)
		return ThrowStmt{Value: value}, nil
	}
	if p.matchIdent("try") {
		return p.tryStmt()
	}
	if p.matchIdent("return") {
		if p.check(TokenSemicolon) || p.check(TokenRightBrace) || p.check(TokenEOF) {
			p.optional(TokenSemicolon)
			return ReturnStmt{}, nil
		}
		value, err := p.expression()
		if err != nil {
			return nil, err
		}
		p.optional(TokenSemicolon)
		return ReturnStmt{Value: value}, nil
	}
	expr, err := p.expression()
	if err != nil {
		return nil, err
	}
	if p.match(TokenEqual, TokenPlusEqual, TokenMinusEqual) {
		operator := p.prev().Kind
		value, err := p.expression()
		if err != nil {
			return nil, err
		}
		p.optional(TokenSemicolon)
		return AssignStmt{Target: expr, Operator: operator, Value: value}, nil
	}
	p.optional(TokenSemicolon)
	return ExprStmt{Expr: expr}, nil
}

func (p *Parser) tryStmt() (Stmt, error) {
	body, err := p.block()
	if err != nil {
		return nil, err
	}
	var catchName string
	var catchBody *BlockStmt
	if p.matchIdent("catch") {
		if _, err := p.consume(TokenLeftParen, "("); err != nil {
			return nil, err
		}
		name, err := p.consumeIdent("catch variable")
		if err != nil {
			return nil, err
		}
		catchName = name.Text
		if _, err := p.consume(TokenRightParen, ")"); err != nil {
			return nil, err
		}
		catchBody, err = p.block()
		if err != nil {
			return nil, err
		}
	}
	var finally *BlockStmt
	if p.matchIdent("finally") {
		finally, err = p.block()
		if err != nil {
			return nil, err
		}
	}
	if catchBody == nil && finally == nil {
		return nil, p.errorf("try statement must have a catch or finally block")
	}
	return TryStmt{Body: body, CatchName: catchName, CatchBody: catchBody, Finally: finally}, nil
}

func (p *Parser) letStmt() (Stmt, error) {
	name, err := p.consumeIdent("variable name")
	if err != nil {
		return nil, err
	}
	if _, err := p.consume(TokenEqual, "="); err != nil {
		return nil, err
	}
	value, err := p.expression()
	if err != nil {
		return nil, err
	}
	p.optional(TokenSemicolon)
	return LetStmt{Name: name.Text, Value: value}, nil
}

func (p *Parser) importStmt() (Stmt, error) {
	if p.check(TokenIdent) && p.peekKind(1) == TokenIdent && p.tokens[p.pos+1].Text == "from" {
		namespace := p.advance().Text
		p.advance()
		source, err := p.consume(TokenString, "module path")
		if err != nil {
			return nil, err
		}
		p.optional(TokenSemicolon)
		return ImportStmt{Namespace: namespace, Source: source.Text}, nil
	}
	if _, err := p.consume(TokenLeftBrace, "{"); err != nil {
		return nil, err
	}
	bindings := []ImportBinding{}
	if p.check(TokenRightBrace) {
		return nil, p.errorf("import must contain at least one name")
	}
	for {
		exported, err := p.consumeIdent("export name")
		if err != nil {
			return nil, err
		}
		local := exported.Text
		if p.matchIdent("as") {
			alias, aliasErr := p.consumeIdent("import alias")
			if aliasErr != nil {
				return nil, aliasErr
			}
			local = alias.Text
		}
		bindings = append(bindings, ImportBinding{Exported: exported.Text, Local: local})
		if !p.match(TokenComma) {
			break
		}
	}
	if _, err := p.consume(TokenRightBrace, "}"); err != nil {
		return nil, err
	}
	if !p.matchIdent("from") {
		return nil, p.errorf("expected 'from' after the import list")
	}
	source, err := p.consume(TokenString, "module path")
	if err != nil {
		return nil, err
	}
	p.optional(TokenSemicolon)
	return ImportStmt{Bindings: bindings, Source: source.Text}, nil
}

func (p *Parser) exportStmt() (Stmt, error) {
	var declaration Stmt
	var err error
	switch {
	case p.matchIdent("let"):
		declaration, err = p.letStmt()
	case p.matchIdent("function"):
		declaration, err = p.functionStmt()
	default:
		return nil, p.errorf("export only supports let or function declarations")
	}
	if err != nil {
		return nil, err
	}
	return ExportStmt{Declaration: declaration}, nil
}

func (p *Parser) functionStmt() (Stmt, error) {
	name, err := p.consumeIdent("function name")
	if err != nil {
		return nil, err
	}
	params, err := p.functionParameters()
	if err != nil {
		return nil, err
	}
	body, err := p.block()
	if err != nil {
		return nil, err
	}
	return FunctionStmt{Name: name.Text, Params: params, Body: body, Position: p.sourcePosition(name)}, nil
}

func (p *Parser) functionParameters() ([]Parameter, error) {
	if _, err := p.consume(TokenLeftParen, "("); err != nil {
		return nil, err
	}
	params := []Parameter{}
	seen := map[string]struct{}{}
	optionalSeen := false
	if !p.check(TokenRightParen) {
		for {
			param, e := p.consumeIdent("parameter name")
			if e != nil {
				return nil, e
			}
			if _, exists := seen[param.Text]; exists {
				return nil, p.errorAt(param, "parameter %q is declared more than once", param.Text)
			}
			seen[param.Text] = struct{}{}
			parameter := Parameter{Name: param.Text, Position: p.sourcePosition(param)}
			if p.match(TokenEqual) {
				optionalSeen = true
				parameter.Default, e = p.expression()
				if e != nil {
					return nil, e
				}
			} else if optionalSeen {
				return nil, p.errorAt(param, "required parameters cannot follow default parameters")
			}
			params = append(params, parameter)
			if !p.match(TokenComma) {
				break
			}
		}
	}
	if _, err := p.consume(TokenRightParen, ")"); err != nil {
		return nil, err
	}
	return params, nil
}

func (p *Parser) ifStmt() (Stmt, error) {
	cond, err := p.expression()
	if err != nil {
		return nil, err
	}
	thenBlock, err := p.block()
	if err != nil {
		return nil, err
	}
	var elseBlock *BlockStmt
	if p.matchIdent("else") {
		// dukung else if dengan membungkus IfStmt berikutnya ke dalam block else.
		if p.matchIdent("if") {
			nested, nestedErr := p.ifStmt()
			if nestedErr != nil {
				return nil, nestedErr
			}
			elseBlock = &BlockStmt{Statements: []Stmt{nested}}
		} else {
			elseBlock, err = p.block()
			if err != nil {
				return nil, err
			}
		}
	}
	return IfStmt{Cond: cond, Then: thenBlock, Else: elseBlock}, nil
}

func (p *Parser) forStmt() (Stmt, error) {
	name, err := p.consumeIdent("loop variable")
	if err != nil {
		return nil, err
	}
	valueName := ""
	if p.match(TokenComma) {
		value, err := p.consumeIdent("second loop variable")
		if err != nil {
			return nil, err
		}
		if value.Text == name.Text {
			return nil, p.errorAt(value, "loop variables must have different names")
		}
		valueName = value.Text
	}
	if !p.matchIdent("in") {
		return nil, p.errorf("expected 'in'")
	}
	start, err := p.expression()
	if err != nil {
		return nil, err
	}
	if p.match(TokenRange) {
		if valueName != "" {
			return nil, p.errorf("range loops accept only one loop variable")
		}
		end, err := p.expression()
		if err != nil {
			return nil, err
		}
		body, err := p.block()
		if err != nil {
			return nil, err
		}
		return ForStmt{Name: name.Text, Start: start, End: end, Body: body}, nil
	}
	body, err := p.block()
	if err != nil {
		return nil, err
	}
	return ForStmt{Name: name.Text, ValueName: valueName, Iterable: start, Body: body}, nil
}

func (p *Parser) whileStmt() (Stmt, error) {
	cond, err := p.expression()
	if err != nil {
		return nil, err
	}
	body, err := p.block()
	if err != nil {
		return nil, err
	}
	return WhileStmt{Cond: cond, Body: body}, nil
}

func (p *Parser) block() (*BlockStmt, error) {
	if _, err := p.consume(TokenLeftBrace, "{"); err != nil {
		return nil, err
	}
	b := &BlockStmt{}
	for !p.check(TokenRightBrace) && !p.check(TokenEOF) {
		stmt, err := p.statement()
		if err != nil {
			return nil, err
		}
		b.Statements = append(b.Statements, stmt)
	}
	if _, err := p.consume(TokenRightBrace, "}"); err != nil {
		return nil, err
	}
	return b, nil
}

func (p *Parser) expression() (expr Expr, err error) {
	start := p.peek()
	expr, err = p.logicalOr()
	if err == nil && expr != nil {
		expr = LocatedExpr{Expression: expr, Position: p.sourcePosition(start)}
	}
	return expr, err
}
func (p *Parser) logicalOr() (Expr, error) {
	left, err := p.logicalAnd()
	if err != nil {
		return nil, err
	}
	for p.match(TokenOrOr) {
		operator := p.prev()
		right, e := p.logicalAnd()
		if e != nil {
			return nil, e
		}
		left = LocatedExpr{Expression: BinaryExpr{Left: left, Op: TokenOrOr, Right: right}, Position: p.sourcePosition(operator)}
	}
	return left, nil
}
func (p *Parser) logicalAnd() (Expr, error) {
	left, err := p.equality()
	if err != nil {
		return nil, err
	}
	for p.match(TokenAndAnd) {
		operator := p.prev()
		right, e := p.equality()
		if e != nil {
			return nil, e
		}
		left = LocatedExpr{Expression: BinaryExpr{Left: left, Op: TokenAndAnd, Right: right}, Position: p.sourcePosition(operator)}
	}
	return left, nil
}
func (p *Parser) equality() (Expr, error) {
	left, err := p.comparison()
	if err != nil {
		return nil, err
	}
	for p.match(TokenEqualEqual, TokenBangEqual) {
		operator := p.prev()
		op := operator.Kind
		right, e := p.comparison()
		if e != nil {
			return nil, e
		}
		left = LocatedExpr{Expression: BinaryExpr{Left: left, Op: op, Right: right}, Position: p.sourcePosition(operator)}
	}
	return left, nil
}
func (p *Parser) comparison() (Expr, error) {
	left, err := p.term()
	if err != nil {
		return nil, err
	}
	for p.match(TokenLess, TokenLessEqual, TokenGreater, TokenGreaterEqual) {
		operator := p.prev()
		op := operator.Kind
		right, e := p.term()
		if e != nil {
			return nil, e
		}
		left = LocatedExpr{Expression: BinaryExpr{Left: left, Op: op, Right: right}, Position: p.sourcePosition(operator)}
	}
	return left, nil
}
func (p *Parser) term() (Expr, error) {
	left, err := p.factor()
	if err != nil {
		return nil, err
	}
	for p.match(TokenPlus, TokenMinus) {
		operator := p.prev()
		op := operator.Kind
		right, e := p.factor()
		if e != nil {
			return nil, e
		}
		left = LocatedExpr{Expression: BinaryExpr{Left: left, Op: op, Right: right}, Position: p.sourcePosition(operator)}
	}
	return left, nil
}
func (p *Parser) factor() (Expr, error) {
	left, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.match(TokenStar, TokenSlash, TokenPercent) {
		operator := p.prev()
		op := operator.Kind
		right, e := p.unary()
		if e != nil {
			return nil, e
		}
		left = LocatedExpr{Expression: BinaryExpr{Left: left, Op: op, Right: right}, Position: p.sourcePosition(operator)}
	}
	return left, nil
}
func (p *Parser) unary() (Expr, error) {
	if p.match(TokenBang, TokenMinus, TokenPlus) {
		operator := p.prev()
		op := operator.Kind
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		return LocatedExpr{Expression: UnaryExpr{Op: op, Right: r}, Position: p.sourcePosition(operator)}, nil
	}
	return p.call()
}
func (p *Parser) call() (Expr, error) {
	expr, err := p.primary()
	if err != nil {
		return nil, err
	}
	for {
		if p.match(TokenLeftParen) {
			position := sourcePositionOfExpr(expr)
			args := []Expr{}
			if !p.check(TokenRightParen) {
				for {
					a, e := p.expression()
					if e != nil {
						return nil, e
					}
					args = append(args, a)
					if !p.match(TokenComma) {
						break
					}
				}
			}
			if _, e := p.consume(TokenRightParen, ")"); e != nil {
				return nil, e
			}
			expr = LocatedExpr{Expression: CallExpr{Callee: expr, Args: args}, Position: position}
			continue
		}
		if p.match(TokenDot) {
			position := sourcePositionOfExpr(expr)
			name, e := p.consumeIdent("property name")
			if e != nil {
				return nil, e
			}
			expr = LocatedExpr{Expression: PropertyExpr{Object: expr, Name: name.Text}, Position: position}
			continue
		}
		if p.match(TokenLeftBracket) {
			position := sourcePositionOfExpr(expr)
			idx, e := p.expression()
			if e != nil {
				return nil, e
			}
			if _, e = p.consume(TokenRightBracket, "]"); e != nil {
				return nil, e
			}
			expr = LocatedExpr{Expression: IndexExpr{Object: expr, Index: idx}, Position: position}
			continue
		}
		break
	}
	return expr, nil
}
func (p *Parser) primary() (Expr, error) {
	if p.match(TokenNumber) {
		value, err := parseNumber(p.prev().Text)
		if err != nil {
			return nil, p.errorAt(p.prev(), "invalid number %q", p.prev().Text)
		}
		return LocatedExpr{Expression: LiteralExpr{Value: value}, Position: p.sourcePosition(p.prev())}, nil
	}
	if p.match(TokenString) {
		return LocatedExpr{Expression: LiteralExpr{Value: p.prev().Text}, Position: p.sourcePosition(p.prev())}, nil
	}
	if p.match(TokenTemplateString) {
		token := p.prev()
		expression, err := p.templateExpression(token)
		if err != nil {
			return nil, err
		}
		return LocatedExpr{Expression: expression, Position: p.sourcePosition(token)}, nil
	}
	if p.check(TokenIdent) {
		t := p.advance()
		position := p.sourcePosition(t)
		if t.Text == "function" && p.check(TokenLeftParen) {
			params, err := p.functionParameters()
			if err != nil {
				return nil, err
			}
			body, err := p.block()
			if err != nil {
				return nil, err
			}
			return LocatedExpr{
				Expression: FunctionExpr{Params: params, Body: body, Position: position},
				Position:   position,
			}, nil
		}
		switch t.Text {
		case "true":
			return LocatedExpr{Expression: LiteralExpr{Value: true}, Position: position}, nil
		case "false":
			return LocatedExpr{Expression: LiteralExpr{Value: false}, Position: position}, nil
		case "null":
			return LocatedExpr{Expression: LiteralExpr{Value: nil}, Position: position}, nil
		default:
			return LocatedExpr{Expression: VariableExpr{Name: t.Text}, Position: position}, nil
		}
	}
	if p.match(TokenLeftBracket) {
		position := p.sourcePosition(p.prev())
		items := []Expr{}
		if !p.check(TokenRightBracket) {
			for {
				e, err := p.expression()
				if err != nil {
					return nil, err
				}
				items = append(items, e)
				if !p.match(TokenComma) {
					break
				}
			}
		}
		if _, err := p.consume(TokenRightBracket, "]"); err != nil {
			return nil, err
		}
		return LocatedExpr{Expression: ArrayExpr{Items: items}, Position: position}, nil
	}
	if p.match(TokenLeftBrace) {
		position := p.sourcePosition(p.prev())
		entries := []ObjectEntry{}
		if !p.check(TokenRightBrace) {
			for {
				key, err := p.consumeObjectKey()
				if err != nil {
					return nil, err
				}
				if _, err = p.consume(TokenColon, ":"); err != nil {
					return nil, err
				}
				value, err := p.expression()
				if err != nil {
					return nil, err
				}
				entries = append(entries, ObjectEntry{Key: key, Value: value})
				if !p.match(TokenComma) {
					break
				}
			}
		}
		if _, err := p.consume(TokenRightBrace, "}"); err != nil {
			return nil, err
		}
		return LocatedExpr{Expression: ObjectExpr{Entries: entries}, Position: position}, nil
	}
	if p.match(TokenLeftParen) {
		e, err := p.expression()
		if err != nil {
			return nil, err
		}
		if _, err = p.consume(TokenRightParen, ")"); err != nil {
			return nil, err
		}
		return e, nil
	}
	return nil, p.errorf("expected an expression")
}

func (p *Parser) templateExpression(token Token) (Expr, error) {
	runes := []rune(token.Text)
	parts := make([]TemplatePart, 0)
	var text strings.Builder
	flushText := func() {
		if text.Len() > 0 {
			parts = append(parts, TemplatePart{Text: text.String()})
			text.Reset()
		}
	}

	for index := 0; index < len(runes); {
		if runes[index] == '\\' && index+1 < len(runes) {
			escaped := runes[index+1]
			if escaped == '$' && index+2 < len(runes) && runes[index+2] == '{' {
				text.WriteString("${")
				index += 3
				continue
			}
			switch escaped {
			case 'n':
				text.WriteByte('\n')
			case 'r':
				text.WriteByte('\r')
			case 't':
				text.WriteByte('\t')
			default:
				text.WriteRune(escaped)
			}
			index += 2
			continue
		}
		if runes[index] == '$' && index+1 < len(runes) && runes[index+1] == '{' {
			end, ok := templateInterpolationEnd(runes, index+2)
			if !ok {
				return nil, p.errorAt(token, "unterminated string interpolation")
			}
			flushText()
			expressionStart := index + 2
			position := templateSourcePosition(token, runes, expressionStart)
			lexer := newLexerAt(string(runes[expressionStart:end]), p.filename, position.Line, position.Column)
			tokens, err := lexer.Lex()
			if err != nil {
				return nil, err
			}
			parser := newParser(tokens, p.filename)
			expression, err := parser.expression()
			if err != nil {
				return nil, err
			}
			if !parser.check(TokenEOF) {
				return nil, parser.errorf("unexpected token in string interpolation")
			}
			parts = append(parts, TemplatePart{Expression: expression})
			index = end + 1
			continue
		}
		text.WriteRune(runes[index])
		index++
	}
	flushText()
	return TemplateExpr{Parts: parts}, nil
}

func templateSourcePosition(token Token, content []rune, offset int) SourcePosition {
	line, column := token.Line, token.Col+1
	for _, current := range content[:offset] {
		if current == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return SourcePosition{Line: line, Column: column}
}

func (p *Parser) consumeObjectKey() (string, error) {
	if p.match(TokenString) {
		return p.prev().Text, nil
	}
	if p.match(TokenIdent) {
		return p.prev().Text, nil
	}
	return "", p.errorf("expected an object key")
}
func (p *Parser) match(kinds ...TokenKind) bool {
	for _, k := range kinds {
		if p.check(k) {
			p.advance()
			return true
		}
	}
	return false
}
func (p *Parser) matchIdent(s string) bool {
	if p.check(TokenIdent) && p.peek().Text == s {
		p.advance()
		return true
	}
	return false
}
func (p *Parser) optional(kind TokenKind) {
	if p.check(kind) {
		p.advance()
	}
}
func (p *Parser) consume(kind TokenKind, what string) (Token, error) {
	if p.check(kind) {
		return p.advance(), nil
	}
	return Token{}, p.errorf("expected %s", what)
}
func (p *Parser) consumeIdent(what string) (Token, error) { return p.consume(TokenIdent, what) }
func (p *Parser) check(kind TokenKind) bool               { return p.peek().Kind == kind }
func (p *Parser) peek() Token {
	if p.pos >= len(p.tokens) {
		return Token{Kind: TokenEOF}
	}
	return p.tokens[p.pos]
}
func (p *Parser) prev() Token { return p.tokens[p.pos-1] }
func (p *Parser) advance() Token {
	t := p.peek()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return t
}
func (p *Parser) peekKind(n int) TokenKind {
	idx := p.pos + n
	if idx >= len(p.tokens) {
		return TokenEOF
	}
	return p.tokens[idx].Kind
}
func (p *Parser) errorf(format string, args ...interface{}) error {
	return p.errorAt(p.peek(), format, args...)
}

func (p *Parser) errorAt(token Token, format string, args ...interface{}) error {
	return diagnosticAt(
		p.sourcePosition(token),
		"syntax error",
		fmt.Sprintf(format, args...),
	)
}

func (p *Parser) sourcePosition(token Token) SourcePosition {
	return SourcePosition{Filename: p.filename, Line: token.Line, Column: token.Col}
}
