package engine

import (
	"fmt"
	"strconv"
	"strings"
)

type sourceComment struct {
	line int
	text string
}

type sourceFormatter struct {
	output      strings.Builder
	indent      int
	comments    []sourceComment
	nextComment int
}

// Format parses and formats one Geats source file using the canonical style.
func Format(source, filename string) (string, error) {
	program, err := parseProgram(source, filename)
	if err != nil {
		return "", err
	}
	formatter := sourceFormatter{comments: extractLineComments(source)}
	for _, statement := range program.Statements {
		formatter.writeStatement(statement)
		formatter.output.WriteByte('\n')
	}
	formatter.flushComments()
	formatted := formatter.output.String()
	if formatted == "" {
		return "", nil
	}
	return formatted, nil
}

func extractLineComments(source string) []sourceComment {
	runes := []rune(source)
	var comments []sourceComment
	line := 1
	extractCommentsInCode(runes, 0, len(runes), &line, &comments)
	return comments
}

func extractCommentsInCode(runes []rune, start, end int, line *int, comments *[]sourceComment) {
	for index := start; index < end; {
		current := runes[index]
		switch {
		case current == '"':
			index = skipQuotedString(runes, index, end, line)
			continue
		case current == '`':
			templateEnd, ok := templateLiteralEnd(runes, index)
			if ok && templateEnd < end {
				extractCommentsInTemplate(runes, index, templateEnd, line, comments)
				index = templateEnd + 1
				continue
			}
		case current == '/' && index+1 < end && runes[index+1] == '/':
			commentStart, commentLine := index, *line
			for index < end && runes[index] != '\n' {
				index++
			}
			*comments = append(*comments, sourceComment{line: commentLine, text: string(runes[commentStart:index])})
			continue
		case current == '\n':
			*line = *line + 1
		}
		index++
	}
}

func extractCommentsInTemplate(runes []rune, opening, closing int, line *int, comments *[]sourceComment) {
	for index := opening + 1; index < closing; {
		switch {
		case runes[index] == '\\':
			if index+1 < closing && runes[index+1] == '\n' {
				*line = *line + 1
			}
			index += 2
		case runes[index] == '$' && index+1 < closing && runes[index+1] == '{':
			expressionEnd, ok := templateInterpolationEnd(runes, index+2)
			if ok && expressionEnd < closing {
				extractCommentsInCode(runes, index+2, expressionEnd, line, comments)
				index = expressionEnd + 1
			} else {
				index += 2
			}
		default:
			if runes[index] == '\n' {
				*line = *line + 1
			}
			index++
		}
	}
}

func skipQuotedString(runes []rune, start, end int, line *int) int {
	escaped := false
	for index := start + 1; index < end; index++ {
		current := runes[index]
		if current == '\n' {
			*line = *line + 1
		}
		if escaped {
			escaped = false
		} else if current == '\\' {
			escaped = true
		} else if current == '"' {
			return index + 1
		}
	}
	return end
}

func (f *sourceFormatter) writeStatement(statement Stmt) {
	statement, position := unwrapLocatedStmt(statement)
	f.writeCommentsBefore(position.Line)
	f.writeIndent()
	switch statement := statement.(type) {
	case ImportStmt:
		if statement.Namespace != "" {
			f.output.WriteString("import ")
			f.output.WriteString(statement.Namespace)
			f.output.WriteString(" from ")
			f.output.WriteString(quoteGeatsString(statement.Source))
			return
		}
		f.output.WriteString("import { ")
		for index, binding := range statement.Bindings {
			if index > 0 {
				f.output.WriteString(", ")
			}
			f.output.WriteString(binding.Exported)
			if binding.Exported != binding.Local {
				f.output.WriteString(" as ")
				f.output.WriteString(binding.Local)
			}
		}
		f.output.WriteString(" } from ")
		f.output.WriteString(quoteGeatsString(statement.Source))
	case ExportStmt:
		f.output.WriteString("export ")
		f.writeStatementInline(statement.Declaration)
	case LetStmt:
		f.output.WriteString("let ")
		f.output.WriteString(statement.Name)
		f.output.WriteString(" = ")
		f.writeExpression(statement.Value, 0, false)
	case AssignStmt:
		f.writeExpression(statement.Target, 0, false)
		f.output.WriteByte(' ')
		f.output.WriteString(assignmentOperator(statement.Operator))
		f.output.WriteByte(' ')
		f.writeExpression(statement.Value, 0, false)
	case FunctionStmt:
		f.output.WriteString("function ")
		f.output.WriteString(statement.Name)
		f.writeParameters(statement.Params)
		f.output.WriteByte(' ')
		f.writeBlock(statement.Body)
	case IfStmt:
		f.writeIf(statement)
	case ForStmt:
		f.output.WriteString("for ")
		f.output.WriteString(statement.Name)
		if statement.ValueName != "" {
			f.output.WriteString(", ")
			f.output.WriteString(statement.ValueName)
		}
		f.output.WriteString(" in ")
		if statement.Iterable != nil {
			f.writeExpression(statement.Iterable, 0, false)
		} else {
			f.writeExpression(statement.Start, 0, false)
			f.output.WriteString("..")
			f.writeExpression(statement.End, 0, false)
		}
		f.output.WriteByte(' ')
		f.writeBlock(statement.Body)
	case WhileStmt:
		f.output.WriteString("while ")
		f.writeExpression(statement.Cond, 0, false)
		f.output.WriteByte(' ')
		f.writeBlock(statement.Body)
	case BreakStmt:
		f.output.WriteString("break")
	case ContinueStmt:
		f.output.WriteString("continue")
	case ThrowStmt:
		f.output.WriteString("throw ")
		f.writeExpression(statement.Value, 0, false)
	case TryStmt:
		f.output.WriteString("try ")
		f.writeBlock(statement.Body)
		if statement.CatchBody != nil {
			f.output.WriteString(" catch (")
			f.output.WriteString(statement.CatchName)
			f.output.WriteString(") ")
			f.writeBlock(statement.CatchBody)
		}
		if statement.Finally != nil {
			f.output.WriteString(" finally ")
			f.writeBlock(statement.Finally)
		}
	case ReturnStmt:
		f.output.WriteString("return")
		if statement.Value != nil {
			f.output.WriteByte(' ')
			f.writeExpression(statement.Value, 0, false)
		}
	case ExprStmt:
		f.writeExpression(statement.Expr, 0, false)
	default:
		f.output.WriteString(fmt.Sprintf("/* unsupported %T */", statement))
	}
}

func (f *sourceFormatter) writeStatementInline(statement Stmt) {
	statement, _ = unwrapLocatedStmt(statement)
	switch declaration := statement.(type) {
	case LetStmt:
		f.output.WriteString("let ")
		f.output.WriteString(declaration.Name)
		f.output.WriteString(" = ")
		f.writeExpression(declaration.Value, 0, false)
	case FunctionStmt:
		f.output.WriteString("function ")
		f.output.WriteString(declaration.Name)
		f.writeParameters(declaration.Params)
		f.output.WriteByte(' ')
		f.writeBlock(declaration.Body)
	default:
		f.output.WriteString(fmt.Sprintf("/* unsupported %T */", statement))
	}
}

func (f *sourceFormatter) writeIf(statement IfStmt) {
	f.output.WriteString("if ")
	f.writeExpression(statement.Cond, 0, false)
	f.output.WriteByte(' ')
	f.writeBlock(statement.Then)
	if statement.Else == nil {
		return
	}
	if len(statement.Else.Statements) == 1 {
		nested, _ := unwrapLocatedStmt(statement.Else.Statements[0])
		if nestedIf, ok := nested.(IfStmt); ok {
			f.output.WriteString(" else ")
			f.writeIf(nestedIf)
			return
		}
	}
	f.output.WriteString(" else ")
	f.writeBlock(statement.Else)
}

func (f *sourceFormatter) writeBlock(block *BlockStmt) {
	f.output.WriteByte('{')
	if block == nil || len(block.Statements) == 0 {
		f.output.WriteByte('}')
		return
	}
	f.indent++
	for _, statement := range block.Statements {
		f.output.WriteByte('\n')
		f.writeStatement(statement)
	}
	f.output.WriteByte('\n')
	f.indent--
	f.writeIndent()
	f.output.WriteByte('}')
}

func (f *sourceFormatter) writeParameters(parameters []Parameter) {
	f.output.WriteByte('(')
	for index, parameter := range parameters {
		if index > 0 {
			f.output.WriteString(", ")
		}
		f.output.WriteString(parameter.Name)
		if parameter.Default != nil {
			f.output.WriteString(" = ")
			f.writeExpression(parameter.Default, 0, false)
		}
	}
	f.output.WriteByte(')')
}

func (f *sourceFormatter) writeExpression(expression Expr, parentPrecedence int, rightChild bool) {
	expression = unwrapLocatedExpr(expression)
	precedence := expressionPrecedence(expression)
	parenthesize := precedence < parentPrecedence || (rightChild && precedence == parentPrecedence && precedence > 0)
	if parenthesize {
		f.output.WriteByte('(')
	}
	switch expression := expression.(type) {
	case LiteralExpr:
		switch value := expression.Value.(type) {
		case string:
			f.output.WriteString(quoteGeatsString(value))
		case float64:
			f.output.WriteString(strconv.FormatFloat(value, 'f', -1, 64))
		case bool:
			f.output.WriteString(strconv.FormatBool(value))
		case nil:
			f.output.WriteString("null")
		default:
			f.output.WriteString(fmt.Sprint(value))
		}
	case TemplateExpr:
		f.output.WriteByte('`')
		for _, part := range expression.Parts {
			if part.Expression == nil {
				f.writeTemplateText(part.Text)
				continue
			}
			f.output.WriteString("${")
			f.writeExpression(part.Expression, 0, false)
			f.output.WriteByte('}')
		}
		f.output.WriteByte('`')
	case VariableExpr:
		f.output.WriteString(expression.Name)
	case ArrayExpr:
		f.output.WriteByte('[')
		for index, item := range expression.Items {
			if index > 0 {
				f.output.WriteString(", ")
			}
			f.writeExpression(item, 0, false)
		}
		f.output.WriteByte(']')
	case ObjectExpr:
		f.output.WriteString("{ ")
		for index, entry := range expression.Entries {
			if index > 0 {
				f.output.WriteString(", ")
			}
			f.output.WriteString(quoteGeatsString(entry.Key))
			f.output.WriteString(": ")
			f.writeExpression(entry.Value, 0, false)
		}
		if len(expression.Entries) > 0 {
			f.output.WriteByte(' ')
		}
		f.output.WriteByte('}')
	case IndexExpr:
		f.writeExpression(expression.Object, precedence, false)
		f.output.WriteByte('[')
		f.writeExpression(expression.Index, 0, false)
		f.output.WriteByte(']')
	case PropertyExpr:
		f.writeExpression(expression.Object, precedence, false)
		f.output.WriteByte('.')
		f.output.WriteString(expression.Name)
	case CallExpr:
		f.writeExpression(expression.Callee, precedence, false)
		f.output.WriteByte('(')
		for index, argument := range expression.Args {
			if index > 0 {
				f.output.WriteString(", ")
			}
			f.writeExpression(argument, 0, false)
		}
		f.output.WriteByte(')')
	case UnaryExpr:
		f.output.WriteString(tokenOperator(expression.Op))
		f.writeExpression(expression.Right, precedence, true)
	case BinaryExpr:
		f.writeExpression(expression.Left, precedence, false)
		f.output.WriteByte(' ')
		f.output.WriteString(tokenOperator(expression.Op))
		f.output.WriteByte(' ')
		f.writeExpression(expression.Right, precedence, true)
	case FunctionExpr:
		f.output.WriteString("function")
		f.writeParameters(expression.Params)
		f.output.WriteByte(' ')
		f.writeBlock(expression.Body)
	default:
		f.output.WriteString("null")
	}
	if parenthesize {
		f.output.WriteByte(')')
	}
}

func (f *sourceFormatter) writeTemplateText(text string) {
	runes := []rune(text)
	for index, current := range runes {
		switch current {
		case '\\', '`':
			f.output.WriteByte('\\')
			f.output.WriteRune(current)
		case '$':
			if index+1 < len(runes) && runes[index+1] == '{' {
				f.output.WriteByte('\\')
			}
			f.output.WriteRune(current)
		default:
			f.output.WriteRune(current)
		}
	}
}

func expressionPrecedence(expression Expr) int {
	switch expression := expression.(type) {
	case LocatedExpr:
		return expressionPrecedence(expression.Expression)
	case BinaryExpr:
		switch expression.Op {
		case TokenOrOr:
			return 1
		case TokenAndAnd:
			return 2
		case TokenEqualEqual, TokenBangEqual:
			return 3
		case TokenLess, TokenLessEqual, TokenGreater, TokenGreaterEqual:
			return 4
		case TokenPlus, TokenMinus:
			return 5
		case TokenStar, TokenSlash, TokenPercent:
			return 6
		}
	case UnaryExpr:
		return 7
	case CallExpr, IndexExpr, PropertyExpr:
		return 8
	case FunctionExpr:
		return 9
	}
	return 10
}

func tokenOperator(kind TokenKind) string {
	switch kind {
	case TokenPlus:
		return "+"
	case TokenPlusEqual:
		return "+="
	case TokenMinus:
		return "-"
	case TokenMinusEqual:
		return "-="
	case TokenStar:
		return "*"
	case TokenSlash:
		return "/"
	case TokenPercent:
		return "%"
	case TokenEqualEqual:
		return "=="
	case TokenBangEqual:
		return "!="
	case TokenLess:
		return "<"
	case TokenLessEqual:
		return "<="
	case TokenGreater:
		return ">"
	case TokenGreaterEqual:
		return ">="
	case TokenAndAnd:
		return "&&"
	case TokenOrOr:
		return "||"
	case TokenBang:
		return "!"
	default:
		return ""
	}
}

func assignmentOperator(kind TokenKind) string {
	switch kind {
	case TokenPlusEqual:
		return "+="
	case TokenMinusEqual:
		return "-="
	default:
		return "="
	}
}

func (f *sourceFormatter) writeCommentsBefore(line int) {
	for f.nextComment < len(f.comments) &&
		(line == 0 || f.comments[f.nextComment].line < line) {
		if f.output.Len() > 0 && !strings.HasSuffix(f.output.String(), "\n") {
			f.output.WriteByte('\n')
		}
		f.writeIndent()
		f.output.WriteString(f.comments[f.nextComment].text)
		f.output.WriteByte('\n')
		f.nextComment++
	}
}

func (f *sourceFormatter) flushComments() {
	f.writeCommentsBefore(0)
}

func (f *sourceFormatter) writeIndent() {
	f.output.WriteString(strings.Repeat("    ", f.indent))
}

func unwrapLocatedStmt(statement Stmt) (Stmt, SourcePosition) {
	if located, ok := statement.(LocatedStmt); ok {
		return located.Statement, located.Position
	}
	return statement, SourcePosition{}
}

func quoteGeatsString(value string) string {
	value = strings.NewReplacer(
		"\\", "\\\\",
		"\"", "\\\"",
		"\n", "\\n",
		"\r", "\\r",
		"\t", "\\t",
	).Replace(value)
	return `"` + value + `"`
}
