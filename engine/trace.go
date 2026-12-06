package engine

import (
	"fmt"
	"strings"
)

func (r *moduleRuntime) traceStatement(position SourcePosition, stmt Stmt) error {
	if r.traceWriter == nil {
		return nil
	}
	r.traceMu.Lock()
	defer r.traceMu.Unlock()
	_, err := fmt.Fprintf(r.traceWriter, "%s:%d:%d %s\n",
		position.Filename, position.Line, position.Column, statementTraceLabel(stmt))
	return err
}

func statementTraceLabel(stmt Stmt) string {
	for {
		located, ok := stmt.(LocatedStmt)
		if !ok {
			break
		}
		stmt = located.Statement
	}
	switch statement := stmt.(type) {
	case ImportStmt:
		return "import " + statement.Source
	case ExportStmt:
		return "export " + statementTraceLabel(statement.Declaration)
	case LetStmt:
		return "let " + statement.Name
	case AssignStmt:
		return "assignment"
	case FunctionStmt:
		return "function " + statement.Name
	case IfStmt:
		return "if"
	case ForStmt:
		return "for " + statement.Name
	case WhileStmt:
		return "while"
	case BreakStmt:
		return "break"
	case ContinueStmt:
		return "continue"
	case ThrowStmt:
		return "throw"
	case TryStmt:
		return "try"
	case ReturnStmt:
		return "return"
	case ExprStmt:
		return "expression"
	default:
		return strings.TrimPrefix(fmt.Sprintf("%T", stmt), "engine.")
	}
}
