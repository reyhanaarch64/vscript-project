package engine

import (
	"errors"
	"fmt"
	"strings"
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
	Stack    []CallFrame
}

type ExitError struct {
	Code         int
	CleanupError error
}

func (e *ExitError) Error() string {
	if e.CleanupError != nil {
		return fmt.Sprintf("script requested exit with status %d; cleanup failed: %v", e.Code, e.CleanupError)
	}
	return fmt.Sprintf("script requested exit with status %d", e.Code)
}

func (e *ExitError) Unwrap() error {
	return e.CleanupError
}

type CallFrame struct {
	Function    string
	CallSite    SourcePosition
	Declaration SourcePosition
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
		"stack":   callStackValue(diagnostic.Stack),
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
				if value, valid := exactIntFromFloat(line); valid {
					originalPosition.Line = value
				}
			}
			if column, ok := fields["column"].(float64); ok {
				if value, valid := exactIntFromFloat(column); valid {
					originalPosition.Column = value
				}
			}
			return &DiagnosticError{
				Position: originalPosition,
				Kind:     errorKind(code),
				Message:  message,
				Stack:    callStackFromValue(fields["stack"]),
			}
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
		return &DiagnosticError{
			Position: position,
			Kind:     diagnostic.Kind,
			Message:  diagnostic.Message,
			Stack:    diagnostic.Stack,
		}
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
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			parts := make([]string, 0)
			for i, child := range joined.Unwrap() {
				if i == 0 {
					parts = append(parts, FormatError(child))
				} else {
					parts = append(parts, "cleanup error: "+FormatError(child))
				}
			}
			return strings.Join(parts, "\n")
		}
		return "error E9001: " + err.Error()
	}
	message := diagnostic.Error()
	if diagnostic.Position.Line > 0 && diagnostic.Position.Filename != "" {
		message = fmt.Sprintf("%s:%d:%d: error %s: %s",
			diagnostic.Position.Filename,
			diagnostic.Position.Line,
			diagnostic.Position.Column,
			errorCode(diagnostic.Kind),
			diagnostic.Message,
		)
	}
	for i := len(diagnostic.Stack) - 1; i >= 0; i-- {
		frame := diagnostic.Stack[i]
		if frame.CallSite.Line > 0 {
			message += fmt.Sprintf("\nin %s called at %s", frame.Function, formatSourcePosition(frame.CallSite))
		} else if frame.Declaration.Line > 0 {
			message += fmt.Sprintf("\nin %s defined at %s", frame.Function, formatSourcePosition(frame.Declaration))
		} else {
			message += "\nin " + frame.Function
		}
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		children := joined.Unwrap()
		if len(children) > 1 {
			for _, child := range children[1:] {
				message += "\ncleanup error: " + FormatError(child)
			}
		}
	}
	return message
}

func formatSourcePosition(position SourcePosition) string {
	if position.Filename == "" {
		return fmt.Sprintf("line %d, column %d", position.Line, position.Column)
	}
	return fmt.Sprintf("%s:%d:%d", position.Filename, position.Line, position.Column)
}

func callStackValue(stack []CallFrame) *geatsArray {
	out := make([]interface{}, len(stack))
	for i, frame := range stack {
		file, line, column := frame.CallSite.Filename, frame.CallSite.Line, frame.CallSite.Column
		location := "call"
		if line == 0 {
			file, line, column = frame.Declaration.Filename, frame.Declaration.Line, frame.Declaration.Column
			location = "definition"
		}
		var fileValue, lineValue, columnValue interface{}
		if file != "" {
			fileValue = file
		}
		if line > 0 {
			lineValue = float64(line)
		}
		if column > 0 {
			columnValue = float64(column)
		}
		out[i] = map[string]interface{}{
			"function": frame.Function,
			"file":     fileValue,
			"line":     lineValue,
			"column":   columnValue,
			"location": location,
		}
	}
	return newGeatsArray(out)
}

func callStackFromValue(value interface{}) []CallFrame {
	items, ok := arrayValues(value)
	if !ok {
		return nil
	}
	stack := make([]CallFrame, 0, len(items))
	for _, item := range items {
		fields, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		function, ok := fields["function"].(string)
		if !ok {
			continue
		}
		position := SourcePosition{}
		position.Filename, _ = fields["file"].(string)
		if line, ok := fields["line"].(float64); ok {
			if value, valid := exactIntFromFloat(line); valid {
				position.Line = value
			}
		}
		if column, ok := fields["column"].(float64); ok {
			if value, valid := exactIntFromFloat(column); valid {
				position.Column = value
			}
		}
		frame := CallFrame{Function: function}
		if fields["location"] == "definition" {
			frame.Declaration = position
		} else {
			frame.CallSite = position
		}
		stack = append(stack, frame)
	}
	return stack
}

func thrownValueHasStack(value interface{}) bool {
	fields, ok := value.(map[string]interface{})
	if !ok {
		return false
	}
	return len(callStackFromValue(fields["stack"])) > 0
}

func addCallStack(err error, env *Env) error {
	if err == nil || env == nil || len(env.callStack) == 0 {
		return err
	}
	var diagnostic *DiagnosticError
	if !errors.As(err, &diagnostic) || len(diagnostic.Stack) > 0 {
		return err
	}
	return &DiagnosticError{
		Position: diagnostic.Position,
		Kind:     diagnostic.Kind,
		Message:  diagnostic.Message,
		Stack:    append([]CallFrame(nil), env.callStack...),
	}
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
