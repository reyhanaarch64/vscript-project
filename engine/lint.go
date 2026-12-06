package engine

import (
	"fmt"
	"sort"
)

type LintIssue struct {
	Position SourcePosition
	Code     string
	Message  string
}

func (i LintIssue) Error() string {
	if i.Position.Line > 0 {
		return fmt.Sprintf("%s:%d:%d: warning %s: %s",
			i.Position.Filename, i.Position.Line, i.Position.Column, i.Code, i.Message)
	}
	return fmt.Sprintf("warning %s: %s", i.Code, i.Message)
}

type lintSymbol struct {
	name     string
	position SourcePosition
	kind     string
	reads    int
	exported bool
	arity    *functionArity
}

type functionArity struct {
	minimum int
	maximum int
}

type lintScope struct {
	parent  *lintScope
	symbols map[string]*lintSymbol
}

type sourceLinter struct {
	issues []LintIssue
}

// Lint parses source and reports unused declarations, shadowing, and known arity errors.
func Lint(source, filename string) ([]LintIssue, error) {
	program, err := parseProgram(source, filename)
	if err != nil {
		return nil, err
	}
	linter := &sourceLinter{}
	root := &lintScope{symbols: make(map[string]*lintSymbol)}
	for name, arity := range map[string]functionArity{
		"input":    {minimum: 0, maximum: 1},
		"exit":     {minimum: 1, maximum: 1},
		"assert":   {minimum: 1, maximum: 2},
		"push":     {minimum: 2, maximum: 2},
		"pop":      {minimum: 1, maximum: 1},
		"contains": {minimum: 2, maximum: 2},
		"join":     {minimum: 1, maximum: 2},
		"slice":    {minimum: 2, maximum: 3},
		"keys":     {minimum: 1, maximum: 1},
		"values":   {minimum: 1, maximum: 1},
		"hasKey":   {minimum: 2, maximum: 2},
	} {
		root.symbols[name] = &lintSymbol{name: name, kind: "builtin", arity: &arity, exported: true}
	}
	root.symbols["print"] = &lintSymbol{name: "print", kind: "builtin", exported: true}
	for _, statement := range program.Statements {
		linter.walkStatement(statement, root, false)
	}
	linter.reportUnused(root)
	sort.SliceStable(linter.issues, func(i, j int) bool {
		if linter.issues[i].Position.Line != linter.issues[j].Position.Line {
			return linter.issues[i].Position.Line < linter.issues[j].Position.Line
		}
		if linter.issues[i].Position.Column != linter.issues[j].Position.Column {
			return linter.issues[i].Position.Column < linter.issues[j].Position.Column
		}
		return linter.issues[i].Code < linter.issues[j].Code
	})
	return linter.issues, nil
}

func (l *sourceLinter) walkStatement(statement Stmt, scope *lintScope, exported bool) {
	statement, position := unwrapLocatedStmt(statement)
	switch statement := statement.(type) {
	case ImportStmt:
		if statement.Namespace != "" {
			l.declare(scope, statement.Namespace, "import", position, nil, exported)
			return
		}
		for _, binding := range statement.Bindings {
			l.declare(scope, binding.Local, "import", position, nil, exported)
		}
	case ExportStmt:
		l.walkStatement(statement.Declaration, scope, true)
	case LetStmt:
		l.walkExpression(statement.Value, scope)
		var arity *functionArity
		if function, ok := unwrapLocatedExpr(statement.Value).(FunctionExpr); ok {
			arity = arityOf(function.Params)
		}
		l.declare(scope, statement.Name, "variable", position, arity, exported)
	case AssignStmt:
		if statement.Operator == TokenPlusEqual || statement.Operator == TokenMinusEqual {
			l.walkExpression(statement.Target, scope)
		} else {
			l.walkAssignmentTarget(statement.Target, scope)
		}
		l.walkExpression(statement.Value, scope)
		if variable, ok := unwrapLocatedExpr(statement.Target).(VariableExpr); ok {
			if symbol := scope.lookup(variable.Name); symbol != nil {
				if function, ok := unwrapLocatedExpr(statement.Value).(FunctionExpr); ok {
					symbol.arity = arityOf(function.Params)
				}
			}
		}
	case FunctionStmt:
		arity := arityOf(statement.Params)
		l.declare(scope, statement.Name, "function", position, arity, exported)
		child := &lintScope{parent: scope, symbols: make(map[string]*lintSymbol)}
		l.walkParameters(statement.Params, child)
		l.walkBlock(statement.Body, child)
		l.reportUnused(child)
	case IfStmt:
		l.walkExpression(statement.Cond, scope)
		l.walkBlock(statement.Then, scope)
		l.walkBlock(statement.Else, scope)
	case ForStmt:
		if statement.Iterable != nil {
			l.walkExpression(statement.Iterable, scope)
		} else {
			l.walkExpression(statement.Start, scope)
			l.walkExpression(statement.End, scope)
		}
		l.declare(scope, statement.Name, "loop variable", position, nil, false)
		if statement.ValueName != "" {
			l.declare(scope, statement.ValueName, "loop variable", position, nil, false)
		}
		l.walkBlock(statement.Body, scope)
	case WhileStmt:
		l.walkExpression(statement.Cond, scope)
		l.walkBlock(statement.Body, scope)
	case ThrowStmt:
		l.walkExpression(statement.Value, scope)
	case TryStmt:
		l.walkBlock(statement.Body, scope)
		if statement.CatchBody != nil {
			catchScope := &lintScope{parent: scope, symbols: make(map[string]*lintSymbol)}
			l.declare(catchScope, statement.CatchName, "catch variable", position, nil, false)
			l.walkBlock(statement.CatchBody, catchScope)
			l.reportUnused(catchScope)
		}
		l.walkBlock(statement.Finally, scope)
	case ReturnStmt:
		l.walkExpression(statement.Value, scope)
	case ExprStmt:
		l.walkExpression(statement.Expr, scope)
	}
}

func (l *sourceLinter) walkParameters(parameters []Parameter, scope *lintScope) {
	for _, parameter := range parameters {
		l.walkExpression(parameter.Default, scope)
		l.declare(scope, parameter.Name, "parameter", parameter.Position, nil, true)
	}
}

func (l *sourceLinter) walkBlock(block *BlockStmt, scope *lintScope) {
	if block == nil {
		return
	}
	for _, statement := range block.Statements {
		l.walkStatement(statement, scope, false)
	}
}

func (l *sourceLinter) walkAssignmentTarget(target Expr, scope *lintScope) {
	target = unwrapLocatedExpr(target)
	switch target := target.(type) {
	case PropertyExpr:
		l.walkExpression(target.Object, scope)
	case IndexExpr:
		l.walkExpression(target.Object, scope)
		l.walkExpression(target.Index, scope)
	}
}

func (l *sourceLinter) walkExpression(expression Expr, scope *lintScope) {
	if expression == nil {
		return
	}
	position := sourcePositionOfExpr(expression)
	expression = unwrapLocatedExpr(expression)
	switch expression := expression.(type) {
	case VariableExpr:
		if symbol := scope.lookup(expression.Name); symbol != nil {
			symbol.reads++
		}
	case ArrayExpr:
		for _, item := range expression.Items {
			l.walkExpression(item, scope)
		}
	case ObjectExpr:
		for _, entry := range expression.Entries {
			l.walkExpression(entry.Value, scope)
		}
	case IndexExpr:
		l.walkExpression(expression.Object, scope)
		l.walkExpression(expression.Index, scope)
	case PropertyExpr:
		l.walkExpression(expression.Object, scope)
	case UnaryExpr:
		l.walkExpression(expression.Right, scope)
	case BinaryExpr:
		l.walkExpression(expression.Left, scope)
		l.walkExpression(expression.Right, scope)
	case TemplateExpr:
		for _, part := range expression.Parts {
			l.walkExpression(part.Expression, scope)
		}
	case CallExpr:
		l.walkExpression(expression.Callee, scope)
		for _, argument := range expression.Args {
			l.walkExpression(argument, scope)
		}
		if variable, ok := unwrapLocatedExpr(expression.Callee).(VariableExpr); ok {
			if symbol := scope.lookup(variable.Name); symbol != nil && symbol.arity != nil {
				count := len(expression.Args)
				if count < symbol.arity.minimum || count > symbol.arity.maximum {
					l.issues = append(l.issues, LintIssue{
						Position: position,
						Code:     "L1003",
						Message: fmt.Sprintf("%s expects %d..%d argument(s), got %d",
							variable.Name, symbol.arity.minimum, symbol.arity.maximum, count),
					})
				}
			}
		}
	case FunctionExpr:
		child := &lintScope{parent: scope, symbols: make(map[string]*lintSymbol)}
		l.walkParameters(expression.Params, child)
		l.walkBlock(expression.Body, child)
		l.reportUnused(child)
	}
}

func (l *sourceLinter) declare(scope *lintScope, name, kind string, position SourcePosition, arity *functionArity, exported bool) {
	if previous := scope.symbols[name]; previous != nil {
		l.issues = append(l.issues, LintIssue{
			Position: position,
			Code:     "L1002",
			Message:  fmt.Sprintf("%s %q is declared more than once in this scope", kind, name),
		})
		return
	}
	if parent := scope.parent.lookup(name); parent != nil && parent.kind != "builtin" {
		l.issues = append(l.issues, LintIssue{
			Position: position,
			Code:     "L1002",
			Message:  fmt.Sprintf("%s %q shadows an outer declaration", kind, name),
		})
	}
	scope.symbols[name] = &lintSymbol{
		name: name, position: position, kind: kind, arity: arity, exported: exported,
	}
}

func (scope *lintScope) lookup(name string) *lintSymbol {
	for current := scope; current != nil; current = current.parent {
		if symbol := current.symbols[name]; symbol != nil {
			return symbol
		}
	}
	return nil
}

func (l *sourceLinter) reportUnused(scope *lintScope) {
	for _, symbol := range scope.symbols {
		if symbol.kind == "builtin" || symbol.kind == "parameter" || symbol.exported || symbol.reads > 0 {
			continue
		}
		l.issues = append(l.issues, LintIssue{
			Position: symbol.position,
			Code:     "L1001",
			Message:  fmt.Sprintf("%s %q is never read", symbol.kind, symbol.name),
		})
	}
}

func arityOf(parameters []Parameter) *functionArity {
	arity := &functionArity{maximum: len(parameters)}
	arity.minimum = arity.maximum
	for _, parameter := range parameters {
		if parameter.Default != nil {
			arity.minimum--
		}
	}
	return arity
}
