package engine

import (
	"errors"
	"fmt"
)

type SourcePosition struct {
	Filename string
	Line     int
	Column   int
}

type LocatedStmt struct {
	Statement Stmt
	Position  SourcePosition
}

func (LocatedStmt) stmtNode() {}

type LocatedExpr struct {
	Expression Expr
	Position   SourcePosition
}

func (LocatedExpr) exprNode() {}

type DiagnosticError struct {
	Position SourcePosition
	Kind     string
	Message  string
}

func (e *DiagnosticError) Error() string {
	if e.Position.Line > 0 {
		if e.Position.Filename != "" {
			return fmt.Sprintf("%s:%d:%d: error %s: %s", e.Position.Filename, e.Position.Line, e.Position.Column, errorCode(e.Kind), e.Message)
		}
		return fmt.Sprintf("line %d, column %d: error %s: %s", e.Position.Line, e.Position.Column, errorCode(e.Kind), e.Message)
	}
	return fmt.Sprintf("error %s: %s", errorCode(e.Kind), e.Message)
}

func errorCode(kind string) string {
	switch kind {
	case "lexical error":
		return "E1001"
	case "syntax error":
		return "E2001"
	case "runtime error":
		return "E3001"
	case "module error":
		return "E4001"
	case "library error":
		return "E5001"
	case "internal error":
		return "E9001"
	default:
		return "E9001"
	}
}

func errorKind(code string) string {
	switch code {
	case "E1001":
		return "lexical error"
	case "E2001":
		return "syntax error"
	case "E3001":
		return "runtime error"
	case "E4001":
		return "module error"
	case "E5001":
		return "library error"
	default:
		return "internal error"
	}
}

func diagnosticAt(position SourcePosition, kind, message string) error {
	return &DiagnosticError{Position: position, Kind: kind, Message: message}
}

func errorValue(err error, fallbackPosition SourcePosition) map[string]interface{} {
	err = addRuntimeLocation(err, fallbackPosition)
	var diagnostic *DiagnosticError
	if !errors.As(err, &diagnostic) {
		diagnostic = &DiagnosticError{Kind: "runtime error", Message: err.Error()}
	}
	var file, line, column interface{}
	if diagnostic.Position.Filename != "" {
		file = diagnostic.Position.Filename
	}
	if diagnostic.Position.Line > 0 {
		line = float64(diagnostic.Position.Line)
	}
	if diagnostic.Position.Column > 0 {
		column = float64(diagnostic.Position.Column)
	}
	return map[string]interface{}{
		"type":    diagnostic.Kind,
		"message": diagnostic.Message,
		"code":    errorCode(diagnostic.Kind),
		"file":    file,
		"line":    line,
		"column":  column,
	}
}

func thrownValueError(value interface{}, position SourcePosition) error {
	if fields, ok := value.(map[string]interface{}); ok {
		message, hasMessage := fields["message"].(string)
		code, hasCode := fields["code"].(string)
		if hasMessage && hasCode {
			originalPosition := position
			if file, ok := fields["file"].(string); ok {
				originalPosition.Filename = file
			}
			if line, ok := fields["line"].(float64); ok {
				originalPosition.Line = int(line)
			}
			if column, ok := fields["column"].(float64); ok {
				originalPosition.Column = int(column)
			}
			return diagnosticAt(originalPosition, errorKind(code), message)
		}
	}
	return diagnosticAt(position, "runtime error", "uncaught thrown value: "+formatValue(value))
}

func addRuntimeLocation(err error, position SourcePosition) error {
	return addErrorLocation(err, position, "runtime error")
}

func addModuleLocation(err error, position SourcePosition) error {
	return addErrorLocation(err, position, "module error")
}

func addErrorLocation(err error, position SourcePosition, kind string) error {
	if err == nil {
		return nil
	}
	var diagnostic *DiagnosticError
	if errors.As(err, &diagnostic) {
		if diagnostic.Position.Line > 0 {
			return err
		}
		return diagnosticAt(position, diagnostic.Kind, diagnostic.Message)
	}
	return diagnosticAt(position, kind, err.Error())
}

func libraryCallError(err error) error {
	if err == nil {
		return nil
	}
	var diagnostic *DiagnosticError
	if errors.As(err, &diagnostic) {
		return err
	}
	return diagnosticAt(SourcePosition{}, "library error", err.Error())
}

func FormatError(err error) string {
	var diagnostic *DiagnosticError
	if !errors.As(err, &diagnostic) {
		return "error E9001: " + err.Error()
	}
	if diagnostic.Position.Line == 0 || diagnostic.Position.Filename == "" {
		return diagnostic.Error()
	}
	return fmt.Sprintf("%s:%d:%d: error %s: %s",
		diagnostic.Position.Filename,
		diagnostic.Position.Line,
		diagnostic.Position.Column,
		errorCode(diagnostic.Kind),
		diagnostic.Message,
	)
}

func unwrapLocatedExpr(expr Expr) Expr {
	for {
		located, ok := expr.(LocatedExpr)
		if !ok {
			return expr
		}
		expr = located.Expression
	}
}

func sourcePositionOfExpr(expr Expr) SourcePosition {
	if located, ok := expr.(LocatedExpr); ok {
		return located.Position
	}
	return SourcePosition{}
}

func sourcePositionOfStmt(stmt Stmt) (Stmt, SourcePosition) {
	if located, ok := stmt.(LocatedStmt); ok {
		return located.Statement, located.Position
	}
	return stmt, SourcePosition{}
}
