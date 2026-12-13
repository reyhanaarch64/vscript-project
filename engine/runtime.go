package engine

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
)

type ModuleSource struct {
	ID            string
	Path          string
	Source        string
	NativeExports map[string]interface{}
}

// ModuleResolver resolves an import relative to its importer.
// ID must be stable and unique for the resolved module; Path is used for nested imports.
type ModuleResolver interface {
	Resolve(importerPath, specifier string) (ModuleSource, error)
}

type FileModuleResolver struct{}

func (FileModuleResolver) Resolve(importerPath, specifier string) (ModuleSource, error) {
	if specifier == "" || (!filepath.IsAbs(specifier) &&
		!strings.HasPrefix(specifier, "./") && !strings.HasPrefix(specifier, "../")) {
		return ModuleSource{}, fmt.Errorf("only relative or absolute module paths are supported: %q", specifier)
	}
	baseDir := "."
	if importerPath != "" {
		baseDir = filepath.Dir(importerPath)
	}
	path := specifier
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	if filepath.Ext(path) == "" {
		path += ".gts"
	}
	if filepath.Ext(path) != ".gts" {
		return ModuleSource{}, fmt.Errorf("module files must use the .gts extension: %q", specifier)
	}
	path, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return ModuleSource{}, fmt.Errorf("failed to resolve module path %q: %w", specifier, err)
	}
	canonicalPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("failed to resolve module %q: %w", specifier, err)
	}
	source, err := os.ReadFile(canonicalPath)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("failed to read module %q: %w", specifier, err)
	}
	return ModuleSource{ID: canonicalPath, Path: canonicalPath, Source: string(source)}, nil
}

type moduleRuntime struct {
	resolver    ModuleResolver
	cache       map[string]map[string]interface{}
	loading     map[string]bool
	stack       []string
	servers     []*httpServerValue
	programArgs []string
	resourceMu  sync.Mutex
	sqliteDBs   []*sqliteDBValue
	inputReader *bufio.Reader
	inputMu     sync.Mutex
	stdout      io.Writer
	stderr      io.Writer
	outputMu    sync.Mutex
	traceWriter io.Writer
	traceMu     sync.Mutex
	testMode    bool
}

func Run(source, filename string) (err error) {
	resolver, err := projectModuleResolverFromWorkingDirectory()
	if err != nil {
		return err
	}
	return runWithResolverAndArgs(source, filename, resolver, nil)
}

// RunWithResolver executes source using the supplied module resolution strategy.
func RunWithResolver(source, filename string, resolver ModuleResolver) (err error) {
	return runWithResolverAndArgs(source, filename, resolver, nil)
}

// RunWithArgs executes source with arguments available through std.os.args().
func RunWithArgs(source, filename string, args []string) (err error) {
	resolver, err := projectModuleResolverFromWorkingDirectory()
	if err != nil {
		return err
	}
	return runWithResolverAndArgs(source, filename, resolver, args)
}

// RunWithTrace executes source and writes a statement trace to traceOutput.
func RunWithTrace(source, filename string, args []string, traceOutput io.Writer) error {
	resolver, err := projectModuleResolverFromWorkingDirectory()
	if err != nil {
		return err
	}
	return runWithResolverOptions(source, filename, resolver, args, traceOutput, false)
}

// RunTest executes source with the test-only assert(condition, message?) builtin.
func RunTest(source, filename string) error {
	resolver, err := projectModuleResolverFromWorkingDirectory()
	if err != nil {
		return err
	}
	return runWithResolverOptions(source, filename, resolver, nil, nil, true)
}

type Session struct {
	filename string
	runtime  *moduleRuntime
	env      *Env
	closed   bool
}

// NewSession creates a persistent runtime session for interactive evaluation.
func NewSession(filename string, args []string) (*Session, error) {
	return NewSessionWithIO(filename, args, os.Stdin, os.Stdout, os.Stderr)
}

// NewSessionWithIO creates a persistent session using the project resolver and explicit streams.
func NewSessionWithIO(filename string, args []string, stdin io.Reader, stdout, stderr io.Writer) (*Session, error) {
	resolver, err := projectModuleResolverFromWorkingDirectory()
	if err != nil {
		return nil, err
	}
	return NewSessionWithResolverAndIO(filename, args, resolver, stdin, stdout, stderr)
}

// NewSessionWithResolver creates a persistent session using the supplied resolver.
func NewSessionWithResolver(filename string, args []string, resolver ModuleResolver) (*Session, error) {
	return NewSessionWithResolverAndIO(filename, args, resolver, os.Stdin, os.Stdout, os.Stderr)
}

// NewSessionWithResolverAndIO creates a session with explicit process streams.
func NewSessionWithResolverAndIO(filename string, args []string, resolver ModuleResolver, stdin io.Reader, stdout, stderr io.Writer) (*Session, error) {
	if resolver == nil {
		return nil, fmt.Errorf("%s: module resolver must not be nil", filename)
	}
	runtime := newModuleRuntimeWithIO(resolver, args, nil, false, stdin, stdout, stderr)
	return &Session{
		filename: filename,
		runtime:  runtime,
		env:      newProgramEnv(filename, runtime),
	}, nil
}

// Eval parses and executes one input chunk in the persistent session environment.
func (s *Session) Eval(source string) (err error) {
	if s.closed {
		return fmt.Errorf("session is closed")
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			if signal, ok := recovered.(programExitSignal); ok {
				err = &ExitError{Code: signal.code}
			} else {
				err = recoveredRuntimeError(recovered, s.filename)
			}
		}
	}()
	program, err := parseProgram(source, s.filename)
	if err != nil {
		return err
	}
	_, err = s.runtime.executeProgram(program, s.filename, s.env)
	return err
}

// Close releases resources owned by the interactive session.
func (s *Session) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return libraryCallError(errors.Join(s.runtime.closeServers(), s.runtime.closeSQLiteDatabases()))
}

func projectModuleResolverFromWorkingDirectory() (ProjectModuleResolver, error) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		return ProjectModuleResolver{}, fmt.Errorf("failed to get the working directory for packages: %w", err)
	}
	resolver, err := NewProjectModuleResolver(workingDirectory)
	if err != nil {
		return ProjectModuleResolver{}, err
	}
	return resolver, nil
}

func runWithResolverAndArgs(source, filename string, resolver ModuleResolver, args []string) (err error) {
	return runWithResolverOptions(source, filename, resolver, args, nil, false)
}

func runWithResolverOptions(source, filename string, resolver ModuleResolver, args []string, traceOutput io.Writer, testMode bool) (err error) {
	var runtime *moduleRuntime
	defer func() {
		if r := recover(); r != nil {
			if signal, ok := r.(programExitSignal); ok {
				err = &ExitError{Code: signal.code}
			} else {
				err = recoveredRuntimeError(r, filename)
			}
		}
		if runtime == nil {
			return
		}
		cleanupErr := errors.Join(runtime.closeServers(), runtime.closeSQLiteDatabases())
		if cleanupErr != nil {
			cleanupErr = libraryCallError(cleanupErr)
			var exitErr *ExitError
			if errors.As(err, &exitErr) {
				exitErr.CleanupError = cleanupErr
			} else {
				err = errors.Join(err, cleanupErr)
			}
		}
	}()
	if resolver == nil {
		return fmt.Errorf("%s: module resolver must not be nil", filename)
	}
	program, err := parseProgram(source, filename)
	if err != nil {
		return err
	}
	runtime = newModuleRuntime(resolver, args, traceOutput, testMode)
	env := newProgramEnv(filename, runtime)
	_, err = runtime.executeProgram(program, filename, env)
	if err == nil && !testMode {
		err = libraryCallError(runtime.waitForServers())
	}
	return err
}

func newModuleRuntime(resolver ModuleResolver, args []string, traceOutput io.Writer, testMode bool) *moduleRuntime {
	return newModuleRuntimeWithIO(resolver, args, traceOutput, testMode, os.Stdin, os.Stdout, os.Stderr)
}

func newModuleRuntimeWithIO(resolver ModuleResolver, args []string, traceOutput io.Writer, testMode bool,
	stdin io.Reader, stdout, stderr io.Writer) *moduleRuntime {
	if stdin == nil {
		stdin = os.Stdin
	}
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	inputReader, ok := stdin.(*bufio.Reader)
	if !ok {
		inputReader = bufio.NewReader(stdin)
	}
	return &moduleRuntime{
		resolver:    resolver,
		cache:       map[string]map[string]interface{}{},
		loading:     map[string]bool{},
		programArgs: append([]string(nil), args...),
		inputReader: inputReader,
		stdout:      stdout,
		stderr:      stderr,
		traceWriter: traceOutput,
		testMode:    testMode,
	}
}

func recoveredRuntimeError(recovered interface{}, filename string) error {
	switch signal := recovered.(type) {
	case BreakSignal:
		return diagnosticAt(signal.Position, "runtime error", "break is only valid inside a loop")
	case ContinueSignal:
		return diagnosticAt(signal.Position, "runtime error", "continue is only valid inside a loop")
	case ReturnSignal:
		return diagnosticAt(signal.Position, "runtime error", "return is only valid inside a function")
	case ThrowSignal:
		diagnostic, _ := thrownValueError(signal.Value, signal.Position).(*DiagnosticError)
		if !thrownValueHasStack(signal.Value) {
			diagnostic.Stack = append(diagnostic.Stack, signal.Stack...)
		}
		return diagnostic
	default:
		return diagnosticAt(SourcePosition{Filename: filename}, "internal error", fmt.Sprintf("internal runtime error: %v", recovered))
	}
}

func parseProgram(source, filename string) (*Program, error) {
	tokens, err := newLexer(source, filename).Lex()
	if err != nil {
		return nil, err
	}
	return newParser(tokens, filename).Parse()
}

// CheckSyntax parses Geats source without resolving imports or executing it.
func CheckSyntax(source, filename string) error {
	_, err := parseProgram(source, filename)
	return err
}

// IsIncompleteInput reports whether source ends while the lexer or parser expects more input.
func IsIncompleteInput(source string) bool {
	tokens, err := newLexer(source, "<repl>").Lex()
	if err != nil {
		var diagnostic *DiagnosticError
		return errors.As(err, &diagnostic) && diagnostic.Message == "unterminated string literal"
	}
	parser := newParser(tokens, "<repl>")
	_, err = parser.Parse()
	if err == nil || !parser.check(TokenEOF) {
		return false
	}
	var diagnostic *DiagnosticError
	return errors.As(err, &diagnostic) && diagnostic.Kind == "syntax error"
}

func newProgramEnv(filename string, runtime *moduleRuntime) *Env {
	env := NewEnv(nil)
	env.runtime = runtime
	env.Define("__file", filename)
	env.Define("print", printStream{stdout: runtime.stdout, stderrOutput: runtime.stderr, mu: &runtime.outputMu})
	env.Define("input", inputBuiltin(runtime))
	env.Define("exit", exitBuiltin)
	env.Define("typeOf", typeOfBuiltin)
	if runtime.testMode {
		env.Define("assert", assertBuiltin)
	}
	for name, builtin := range collectionBuiltins() {
		env.Define(name, builtin)
	}
	return env
}

func (r *moduleRuntime) executeProgram(program *Program, filename string, env *Env) (map[string]interface{}, error) {
	exports := map[string]interface{}{}
	for _, stmt := range program.Statements {
		originalStmt := stmt
		stmt, position := sourcePositionOfStmt(stmt)
		switch s := stmt.(type) {
		case ImportStmt:
			moduleExports, err := r.loadModule(filename, s.Source)
			if err != nil {
				return nil, addModuleLocation(err, position)
			}
			if s.Namespace != "" {
				if strings.HasPrefix(s.Source, "std:") {
					if existing, ok := env.Get(s.Namespace); ok {
						namespace, ok := existing.(map[string]interface{})
						if !ok {
							return nil, addModuleLocation(fmt.Errorf("%q already exists and is not a module namespace", s.Namespace), position)
						}
						for name := range moduleExports {
							if _, exists := namespace[name]; exists {
								return nil, addModuleLocation(fmt.Errorf("std.%s is imported more than once", name), position)
							}
						}
						for name, value := range moduleExports {
							namespace[name] = value
						}
						continue
					}
				} else if _, exists := env.Get(s.Namespace); exists {
					return nil, addModuleLocation(fmt.Errorf("namespace import %q is already declared", s.Namespace), position)
				}
				namespace := make(map[string]interface{}, len(moduleExports))
				for name, value := range moduleExports {
					namespace[name] = value
				}
				env.Define(s.Namespace, namespace)
				continue
			}
			bindings := make(map[string]interface{}, len(s.Bindings))
			for _, binding := range s.Bindings {
				value, ok := moduleExports[binding.Exported]
				if !ok {
					return nil, addModuleLocation(fmt.Errorf("module %q does not export %q", s.Source, binding.Exported), position)
				}
				if _, exists := bindings[binding.Local]; exists {
					return nil, addModuleLocation(fmt.Errorf("import name %q is used more than once", binding.Local), position)
				}
				if env.HasLocal(binding.Local) {
					return nil, addModuleLocation(fmt.Errorf("import name %q is already declared", binding.Local), position)
				}
				bindings[binding.Local] = value
			}
			for name, value := range bindings {
				env.Define(name, value)
			}
			continue
		case ExportStmt:
			name, err := exportedDeclarationName(s.Declaration)
			if err != nil {
				return nil, addModuleLocation(err, position)
			}
			if _, exists := exports[name]; exists {
				return nil, addModuleLocation(fmt.Errorf("export name %q is declared more than once", name), position)
			}
			if err := execStmt(s.Declaration, env); err != nil {
				return nil, addRuntimeLocation(err, position)
			}
			value, ok := env.Get(name)
			if !ok {
				return nil, addModuleLocation(fmt.Errorf("export declaration %q was not found", name), position)
			}
			exports[name] = value
			continue
		}
		if err := execStmt(originalStmt, env); err != nil {
			return nil, addRuntimeLocation(err, position)
		}
	}
	return exports, nil
}

func exportedDeclarationName(stmt Stmt) (string, error) {
	switch declaration := stmt.(type) {
	case LetStmt:
		return declaration.Name, nil
	case FunctionStmt:
		return declaration.Name, nil
	default:
		return "", fmt.Errorf("export only supports let or function declarations")
	}
}

func (r *moduleRuntime) loadModule(importerPath, specifier string) (map[string]interface{}, error) {
	module, ok := builtinModuleSource(specifier, r)
	var err error
	if !ok {
		module, err = r.resolver.Resolve(importerPath, specifier)
	}
	if err != nil {
		return nil, err
	}
	if module.ID == "" {
		return nil, fmt.Errorf("module resolver returned an empty ID for %q", specifier)
	}
	if exports, ok := r.cache[module.ID]; ok {
		return exports, nil
	}
	if module.NativeExports != nil {
		r.cache[module.ID] = module.NativeExports
		return module.NativeExports, nil
	}
	if r.loading[module.ID] {
		chain := append(append([]string{}, r.stack...), module.ID)
		return nil, fmt.Errorf("cyclic import detected: %s", strings.Join(chain, " -> "))
	}

	r.loading[module.ID] = true
	r.stack = append(r.stack, module.ID)
	defer func() {
		delete(r.loading, module.ID)
		r.stack = r.stack[:len(r.stack)-1]
	}()

	if module.Path == "" {
		module.Path = module.ID
	}
	program, err := parseProgram(module.Source, module.Path)
	if err != nil {
		return nil, err
	}
	env := newProgramEnv(module.Path, r)
	exports, err := r.executeProgram(program, module.Path, env)
	if err != nil {
		return nil, err
	}
	r.cache[module.ID] = exports
	return exports, nil
}

func execStmt(stmt Stmt, env *Env) error {
	switch s := stmt.(type) {
	case LocatedStmt:
		return execLocatedStmt(s, env)
	case BlockStmt:
		return execBlock(&s, env)
	case *BlockStmt:
		return execBlock(s, env)
	case ExprStmt:
		_, err := eval(s.Expr, env)
		return err
	case LetStmt:
		v, err := eval(s.Value, env)
		if err != nil {
			return err
		}
		env.Define(s.Name, v)
		return nil
	case AssignStmt:
		return assignTarget(s.Target, s.Value, s.Operator, env)
	case FunctionStmt:
		env.Define(s.Name, &Function{
			Name:     s.Name,
			Params:   s.Params,
			Body:     s.Body,
			Closure:  env,
			Position: s.Position,
		})
		return nil
	case ImportStmt:
		return fmt.Errorf("imports are only allowed at the top level")
	case ExportStmt:
		return fmt.Errorf("exports are only allowed at the top level")
	case BreakStmt:
		panic(BreakSignal{})
	case ContinueStmt:
		panic(ContinueSignal{})
	case ThrowStmt:
		value, err := eval(s.Value, env)
		if err != nil {
			return err
		}
		panic(ThrowSignal{Value: value})
	case TryStmt:
		return execTryStmt(s, env, SourcePosition{})
	case ReturnStmt:
		var value interface{}
		if s.Value != nil {
			evaluated, err := eval(s.Value, env)
			if err != nil {
				return err
			}
			value = evaluated
		}
		panic(ReturnSignal{Value: value})
	case IfStmt:
		c, err := eval(s.Cond, env)
		if err != nil {
			return err
		}
		if truth(c) {
			return execBlock(s.Then, env)
		}
		if s.Else != nil {
			return execBlock(s.Else, env)
		}
		return nil
	case ForStmt:
		if s.Iterable != nil {
			return execForEach(s, env)
		}
		startValue, err := eval(s.Start, env)
		if err != nil {
			return err
		}
		endValue, err := eval(s.End, env)
		if err != nil {
			return err
		}
		startNumber, err := numericValue(startValue)
		if err != nil {
			return fmt.Errorf("for loop start value: %w", err)
		}
		endNumber, err := numericValue(endValue)
		if err != nil {
			return fmt.Errorf("for loop end value: %w", err)
		}
		start, startOK := finiteIntFromFloat(startNumber)
		end, endOK := finiteIntFromFloat(endNumber)
		if !startOK || !endOK {
			return fmt.Errorf("for loop bounds must be finite numbers within the supported integer range")
		}
		step := 1
		if start > end {
			step = -1
		}
		for i := start; ; i += step {
			env.Define(s.Name, float64(i))
			control, loopErr := executeLoopBody(s.Body, env)
			if loopErr != nil {
				return loopErr
			}
			if control == 2 {
				break
			}
			if i == end {
				break
			}
		}
		return nil
	case WhileStmt:
		for {
			cond, err := eval(s.Cond, env)
			if err != nil {
				return err
			}
			if !truth(cond) {
				break
			}
			control, loopErr := executeLoopBody(s.Body, env)
			if loopErr != nil {
				return loopErr
			}
			if control == 2 {
				break
			}
		}
		return nil
	default:
		return fmt.Errorf("unsupported statement: %T", stmt)
	}
}

func execForEach(stmt ForStmt, env *Env) error {
	value, err := eval(stmt.Iterable, env)
	if err != nil {
		return err
	}
	if items, ok := arrayValues(value); ok {
		snapshot := append([]interface{}(nil), items...)
		for index, item := range snapshot {
			if stmt.ValueName == "" {
				env.Define(stmt.Name, item)
			} else {
				env.Define(stmt.Name, float64(index))
				env.Define(stmt.ValueName, item)
			}
			control, err := executeLoopBody(stmt.Body, env)
			if err != nil {
				return err
			}
			if control == 2 {
				break
			}
		}
		return nil
	}

	object, ok := value.(map[string]interface{})
	if !ok {
		return fmt.Errorf("for loop value must be an array or object")
	}
	if stmt.ValueName == "" {
		return fmt.Errorf("object iteration requires key and value variables")
	}

	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	type objectEntry struct {
		key   string
		value interface{}
	}
	snapshot := make([]objectEntry, len(keys))
	for index, key := range keys {
		snapshot[index] = objectEntry{key: key, value: object[key]}
	}
	for _, entry := range snapshot {
		env.Define(stmt.Name, entry.key)
		env.Define(stmt.ValueName, entry.value)
		control, err := executeLoopBody(stmt.Body, env)
		if err != nil {
			return err
		}
		if control == 2 {
			break
		}
	}
	return nil
}

func execLocatedStmt(stmt LocatedStmt, env *Env) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			switch signal := recovered.(type) {
			case BreakSignal:
				if signal.Position.Line == 0 {
					signal.Position = stmt.Position
				}
				panic(signal)
			case ContinueSignal:
				if signal.Position.Line == 0 {
					signal.Position = stmt.Position
				}
				panic(signal)
			case ReturnSignal:
				if signal.Position.Line == 0 {
					signal.Position = stmt.Position
				}
				panic(signal)
			case ThrowSignal:
				if signal.Position.Line == 0 {
					signal.Position = stmt.Position
				}
				panic(signal)
			case programExitSignal:
				panic(signal)
			default:
				err = addCallStack(
					diagnosticAt(stmt.Position, "internal error", fmt.Sprintf("internal runtime error: %v", recovered)),
					env,
				)
			}
		}
	}()
	if env != nil && env.runtime != nil {
		if err := env.runtime.traceStatement(stmt.Position, stmt.Statement); err != nil {
			return addRuntimeLocation(err, stmt.Position)
		}
	}
	if tryStmt, ok := stmt.Statement.(TryStmt); ok {
		return addCallStack(addRuntimeLocation(execTryStmt(tryStmt, env, stmt.Position), stmt.Position), env)
	}
	return addCallStack(addRuntimeLocation(execStmt(stmt.Statement, env), stmt.Position), env)
}

func execTryStmt(stmt TryStmt, env *Env, position SourcePosition) error {
	pendingErr, pendingSignal := execBlockCaptured(stmt.Body, env)
	if thrown, ok := pendingSignal.(ThrowSignal); ok && stmt.CatchBody != nil {
		catchEnv := NewEnv(env)
		catchEnv.Define(stmt.CatchName, thrown.Value)
		pendingErr, pendingSignal = execBlockCaptured(stmt.CatchBody, catchEnv)
	} else if pendingErr != nil && stmt.CatchBody != nil {
		catchEnv := NewEnv(env)
		catchEnv.Define(stmt.CatchName, errorValue(pendingErr, position))
		pendingErr, pendingSignal = execBlockCaptured(stmt.CatchBody, catchEnv)
	}

	if stmt.Finally != nil {
		finallyErr, finallySignal := execBlockCaptured(stmt.Finally, env)
		if finallyErr != nil || finallySignal != nil {
			pendingErr, pendingSignal = finallyErr, finallySignal
		}
	}
	if pendingSignal != nil {
		panic(pendingSignal)
	}
	return pendingErr
}

func execBlockCaptured(block *BlockStmt, env *Env) (err error, signal interface{}) {
	defer func() {
		if recovered := recover(); recovered != nil {
			signal = recovered
		}
	}()
	err = execBlock(block, env)
	return err, nil
}

func assignTarget(target Expr, valueExpr Expr, operator TokenKind, env *Env) error {
	if operator == TokenEOF {
		operator = TokenEqual
	}
	target = unwrapLocatedExpr(target)
	if err := validateMutationPath(target); err != nil {
		return err
	}
	switch target := target.(type) {
	case VariableExpr:
		var current interface{}
		if operator != TokenEqual {
			var exists bool
			current, exists = env.Get(target.Name)
			if !exists {
				return fmt.Errorf("cannot use compound assignment on undefined variable %q", target.Name)
			}
		}
		value, err := eval(valueExpr, env)
		if err != nil {
			return err
		}
		if operator != TokenEqual {
			value, err = compoundAssignmentValue(current, value, operator)
			if err != nil {
				return err
			}
		}
		if !env.Set(target.Name, value) {
			env.Define(target.Name, value)
		}
		return nil
	case PropertyExpr:
		object, err := eval(target.Object, env)
		if err != nil {
			return err
		}
		properties, ok := object.(map[string]interface{})
		if !ok || properties == nil {
			return fmt.Errorf("properties can only be assigned on objects")
		}
		current := properties[target.Name]
		value, err := eval(valueExpr, env)
		if err != nil {
			return err
		}
		if operator != TokenEqual {
			value, err = compoundAssignmentValue(current, value, operator)
			if err != nil {
				return err
			}
		}
		properties[target.Name] = value
		return nil
	case IndexExpr:
		object, err := eval(target.Object, env)
		if err != nil {
			return err
		}
		index, err := eval(target.Index, env)
		if err != nil {
			return err
		}
		switch object := object.(type) {
		case *geatsArray:
			if object == nil {
				return fmt.Errorf("cannot assign an index on a null array")
			}
			position, err := arrayAssignmentIndex(index, len(*object))
			if err != nil {
				return err
			}
			current := (*object)[position]
			value, err := eval(valueExpr, env)
			if err != nil {
				return err
			}
			if operator != TokenEqual {
				value, err = compoundAssignmentValue(current, value, operator)
				if err != nil {
					return err
				}
			}
			(*object)[position] = value
			return nil
		case []interface{}:
			position, err := arrayAssignmentIndex(index, len(object))
			if err != nil {
				return err
			}
			current := object[position]
			value, err := eval(valueExpr, env)
			if err != nil {
				return err
			}
			if operator != TokenEqual {
				value, err = compoundAssignmentValue(current, value, operator)
				if err != nil {
					return err
				}
			}
			object[position] = value
			return nil
		case map[string]interface{}:
			if object == nil {
				return fmt.Errorf("cannot assign an index on a null object")
			}
			key := formatValue(index)
			current := object[key]
			value, err := eval(valueExpr, env)
			if err != nil {
				return err
			}
			if operator != TokenEqual {
				value, err = compoundAssignmentValue(current, value, operator)
				if err != nil {
					return err
				}
			}
			object[key] = value
			return nil
		default:
			return fmt.Errorf("indices can only be assigned on arrays or objects")
		}
	default:
		return fmt.Errorf("assignment target must be a variable, property, or index")
	}
}

func compoundAssignmentValue(current, right interface{}, operator TokenKind) (interface{}, error) {
	switch operator {
	case TokenPlusEqual:
		if _, ok := current.(string); ok {
			return formatValue(current) + formatValue(right), nil
		}
		if _, ok := right.(string); ok {
			return formatValue(current) + formatValue(right), nil
		}
		leftNumber, err := numericValue(current)
		if err != nil {
			return nil, err
		}
		rightNumber, err := numericValue(right)
		if err != nil {
			return nil, err
		}
		return leftNumber + rightNumber, nil
	case TokenMinusEqual:
		leftNumber, err := numericValue(current)
		if err != nil {
			return nil, err
		}
		rightNumber, err := numericValue(right)
		if err != nil {
			return nil, err
		}
		return leftNumber - rightNumber, nil
	default:
		return nil, fmt.Errorf("unsupported assignment operator")
	}
}

func validateMutationPath(target Expr) error {
	target = unwrapLocatedExpr(target)
	switch target := target.(type) {
	case VariableExpr:
		return nil
	case PropertyExpr:
		return validateMutationPath(target.Object)
	case IndexExpr:
		return validateMutationPath(target.Object)
	default:
		return fmt.Errorf("assignment target must be a variable or a property/index path rooted in a variable")
	}
}

func arrayAssignmentIndex(index interface{}, length int) (int, error) {
	if !isNumeric(index) {
		return 0, fmt.Errorf("array index must be an integer")
	}
	value, err := numericValue(index)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value {
		return 0, fmt.Errorf("array index must be an integer")
	}
	if value < 0 || value >= float64(length) {
		return 0, fmt.Errorf("array index %v is out of bounds (length %d)", value, length)
	}
	return int(value), nil
}

func executeLoopBody(body *BlockStmt, env *Env) (control int, err error) {
	defer func() {
		if r := recover(); r != nil {
			switch x := r.(type) {
			case BreakSignal:
				control, err = 2, nil
			case ContinueSignal:
				control, err = 1, nil
			case loopError:
				control, err = -1, x.err
			default:
				panic(r)
			}
		}
	}()
	if blockErr := execBlock(body, env); blockErr != nil {
		panic(loopError{blockErr})
	}
	return 0, nil
}

type loopError struct{ err error }

func execBlock(b *BlockStmt, env *Env) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if rs, ok := r.(ReturnSignal); ok {
				panic(rs)
			}
			panic(r)
		}
	}()
	for _, s := range b.Statements {
		if err := execStmt(s, env); err != nil {
			return err
		}
	}
	return nil
}

func eval(expr Expr, env *Env) (interface{}, error) {
	switch e := expr.(type) {
	case LocatedExpr:
		var value interface{}
		var err error
		if call, ok := e.Expression.(CallExpr); ok {
			value, err = evalCallAt(call, env, e.Position)
		} else {
			value, err = eval(e.Expression, env)
		}
		return value, addCallStack(addRuntimeLocation(err, e.Position), env)
	case LiteralExpr:
		return e.Value, nil
	case TemplateExpr:
		var output strings.Builder
		for _, part := range e.Parts {
			if part.Expression == nil {
				output.WriteString(part.Text)
				continue
			}
			value, err := eval(part.Expression, env)
			if err != nil {
				return nil, err
			}
			output.WriteString(formatValue(value))
		}
		return output.String(), nil
	case VariableExpr:
		if v, ok := env.Get(e.Name); ok {
			return v, nil
		}
		return nil, fmt.Errorf("undefined variable %q", e.Name)
	case ArrayExpr:
		out := make([]interface{}, len(e.Items))
		for i, x := range e.Items {
			v, err := eval(x, env)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return newGeatsArray(out), nil
	case ObjectExpr:
		out := make(map[string]interface{}, len(e.Entries))
		for _, entry := range e.Entries {
			v, err := eval(entry.Value, env)
			if err != nil {
				return nil, err
			}
			out[entry.Key] = v
		}
		return out, nil
	case IndexExpr:
		obj, err := eval(e.Object, env)
		if err != nil {
			return nil, err
		}
		idx, err := eval(e.Index, env)
		if err != nil {
			return nil, err
		}
		return indexValue(obj, idx), nil
	case UnaryExpr:
		r, err := eval(e.Right, env)
		if err != nil {
			return nil, err
		}
		switch e.Op {
		case TokenMinus:
			n, err := numericValue(r)
			if err != nil {
				return nil, err
			}
			return -n, nil
		case TokenPlus:
			return numericValue(r)
		case TokenBang:
			return !truth(r), nil
		}
		return nil, nil
	case BinaryExpr:
		return evalBinary(e, env)
	case CallExpr:
		return evalCall(e, env)
	case FunctionExpr:
		return &Function{
			Name:     "<anonymous>",
			Params:   e.Params,
			Body:     e.Body,
			Closure:  env,
			Position: e.Position,
		}, nil
	case PropertyExpr:
		o, err := eval(e.Object, env)
		if err != nil {
			return nil, err
		}
		return property(o, e.Name), nil
	default:
		return nil, fmt.Errorf("unsupported expression")
	}
}
func evalBinary(e BinaryExpr, env *Env) (interface{}, error) {
	l, err := eval(e.Left, env)
	if err != nil {
		return nil, err
	}
	if e.Op == TokenAndAnd && !truth(l) {
		return false, nil
	}
	if e.Op == TokenOrOr && truth(l) {
		return true, nil
	}
	r, err := eval(e.Right, env)
	if err != nil {
		return nil, err
	}
	switch e.Op {
	case TokenPlus:
		if _, ok := l.(string); ok {
			return formatValue(l) + formatValue(r), nil
		}
		if _, ok := r.(string); ok {
			return formatValue(l) + formatValue(r), nil
		}
		left, err := numericValue(l)
		if err != nil {
			return nil, err
		}
		right, err := numericValue(r)
		if err != nil {
			return nil, err
		}
		return left + right, nil
	case TokenMinus:
		left, err := numericValue(l)
		if err != nil {
			return nil, err
		}
		right, err := numericValue(r)
		if err != nil {
			return nil, err
		}
		return left - right, nil
	case TokenStar:
		left, err := numericValue(l)
		if err != nil {
			return nil, err
		}
		right, err := numericValue(r)
		if err != nil {
			return nil, err
		}
		return left * right, nil
	case TokenSlash:
		left, err := numericValue(l)
		if err != nil {
			return nil, err
		}
		right, err := numericValue(r)
		if err != nil {
			return nil, err
		}
		if right == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		return left / right, nil
	case TokenPercent:
		left, err := numericValue(l)
		if err != nil {
			return nil, err
		}
		right, err := numericValue(r)
		if err != nil {
			return nil, err
		}
		if right == 0 {
			return nil, fmt.Errorf("modulo by zero")
		}
		return math.Mod(left, right), nil
	case TokenEqualEqual:
		return valuesEqual(l, r), nil
	case TokenBangEqual:
		return !valuesEqual(l, r), nil
	case TokenLess:
		return compareValues(l, r, e.Op)
	case TokenLessEqual:
		return compareValues(l, r, e.Op)
	case TokenGreater:
		return compareValues(l, r, e.Op)
	case TokenGreaterEqual:
		return compareValues(l, r, e.Op)
	case TokenAndAnd:
		return truth(l) && truth(r), nil
	case TokenOrOr:
		return truth(l) || truth(r), nil
	}
	return nil, nil
}

func compareValues(left, right interface{}, op TokenKind) (bool, error) {
	if leftString, ok := left.(string); ok {
		rightString, ok := right.(string)
		if !ok {
			return false, fmt.Errorf("string comparisons require two string operands")
		}
		switch op {
		case TokenLess:
			return leftString < rightString, nil
		case TokenLessEqual:
			return leftString <= rightString, nil
		case TokenGreater:
			return leftString > rightString, nil
		case TokenGreaterEqual:
			return leftString >= rightString, nil
		}
	}
	leftNumber, err := numericValue(left)
	if err != nil {
		return false, err
	}
	rightNumber, err := numericValue(right)
	if err != nil {
		return false, err
	}
	switch op {
	case TokenLess:
		return leftNumber < rightNumber, nil
	case TokenLessEqual:
		return leftNumber <= rightNumber, nil
	case TokenGreater:
		return leftNumber > rightNumber, nil
	case TokenGreaterEqual:
		return leftNumber >= rightNumber, nil
	default:
		return false, fmt.Errorf("unsupported comparison operator")
	}
}
func evalCall(e CallExpr, env *Env) (interface{}, error) {
	return evalCallAt(e, env, SourcePosition{})
}

func evalCallAt(e CallExpr, env *Env, position SourcePosition) (interface{}, error) {
	callee, err := eval(e.Callee, env)
	if err != nil {
		return nil, err
	}
	args := make([]interface{}, len(e.Args))
	for i, a := range e.Args {
		v, evalErr := eval(a, env)
		if evalErr != nil {
			return nil, evalErr
		}
		args[i] = v
	}
	return callValue(callee, args, env, position)
}

func callValue(callee interface{}, args []interface{}, caller *Env, position SourcePosition) (interface{}, error) {
	switch fn := callee.(type) {
	case func([]interface{}) (interface{}, error):
		value, err := fn(args)
		return value, libraryCallError(err)
	case printStream:
		value, err := fn.call(args)
		return value, libraryCallError(err)
	case *Function:
		return callFunction(fn, args, caller, position)
	default:
		return nil, fmt.Errorf("value is not callable")
	}
}

func callFunction(fn *Function, args []interface{}, caller *Env, callSite SourcePosition) (ret interface{}, err error) {
	required := len(fn.Params)
	for index, parameter := range fn.Params {
		if parameter.Default != nil {
			required = index
			break
		}
	}
	if len(args) < required || len(args) > len(fn.Params) {
		if required == len(fn.Params) {
			return nil, fmt.Errorf("function expects %d argument(s), got %d", len(fn.Params), len(args))
		}
		return nil, fmt.Errorf("function expects between %d and %d argument(s), got %d",
			required, len(fn.Params), len(args))
	}
	child := NewEnv(fn.Closure)
	if caller == nil {
		caller = fn.Closure
	}
	if caller != nil {
		child.runtime = caller.runtime
		child.callStack = append([]CallFrame(nil), caller.callStack...)
	}
	if child.runtime == nil && fn.Closure != nil {
		child.runtime = fn.Closure.runtime
	}
	frame := CallFrame{Function: fn.Name, CallSite: callSite, Declaration: fn.Position}
	child.callStack = append(child.callStack, frame)
	defer func() {
		if r := recover(); r != nil {
			switch x := r.(type) {
			case ReturnSignal:
				ret = x.Value
				err = nil
			case BreakSignal:
				ret = nil
				err = addCallStack(diagnosticAt(x.Position, "runtime error", "break cannot escape a function"), child)
			case ContinueSignal:
				ret = nil
				err = addCallStack(diagnosticAt(x.Position, "runtime error", "continue cannot escape a function"), child)
			case ThrowSignal:
				x.Stack = append([]CallFrame{frame}, x.Stack...)
				panic(x)
			case programExitSignal:
				panic(x)
			default:
				panic(r)
			}
		}
	}()
	for i, parameter := range fn.Params {
		var value interface{}
		if i < len(args) {
			value = args[i]
		} else {
			value, err = eval(parameter.Default, child)
			if err != nil {
				return nil, addCallStack(err, child)
			}
		}
		child.Define(parameter.Name, value)
	}
	err = execBlock(fn.Body, child)
	return nil, addCallStack(err, child)
}
func property(v interface{}, name string) interface{} {
	switch x := v.(type) {
	case printStream:
		switch name {
		case "out":
			return printStream{stdout: x.stdout, stderrOutput: x.stderrOutput, mu: x.mu}
		case "err":
			return printStream{stderr: true, stdout: x.stdout, stderrOutput: x.stderrOutput, mu: x.mu}
		}
	case *httpServerValue:
		return x.property(name)
	case *sqliteDBValue:
		return x.property(name)
	case *sqliteTxValue:
		return x.property(name)
	case map[string]interface{}:
		if value, ok := x[name]; ok {
			return value
		}
		if strings.EqualFold(name, "length") {
			return float64(len(x))
		}
	case *geatsArray:
		if x != nil && strings.EqualFold(name, "length") {
			return float64(len(*x))
		}
	case []interface{}:
		if strings.EqualFold(name, "length") {
			return float64(len(x))
		}
	case string:
		if strings.EqualFold(name, "length") {
			return float64(len([]rune(x)))
		}
	}
	return nil
}

func indexValue(v, index interface{}) interface{} {
	switch x := v.(type) {
	case *geatsArray:
		if x == nil {
			return nil
		}
		n, err := numericValue(index)
		if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && math.Trunc(n) == n && n < float64(len(*x)) {
			return (*x)[int(n)]
		}
	case []interface{}:
		n, err := numericValue(index)
		if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && math.Trunc(n) == n && n < float64(len(x)) {
			return x[int(n)]
		}
	case map[string]interface{}:
		return x[formatValue(index)]
	case string:
		r := []rune(x)
		n, err := numericValue(index)
		if err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && math.Trunc(n) == n && n < float64(len(r)) {
			return string(r[int(n)])
		}
	}
	return nil
}

func valuesEqual(a, b interface{}) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if isNumeric(a) && isNumeric(b) {
		left, _ := numericValue(a)
		right, _ := numericValue(b)
		return left == right
	}
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false
	}
	return reflect.DeepEqual(a, b)
}

func isNumeric(v interface{}) bool {
	switch v.(type) {
	case float64, float32, int, int64:
		return true
	default:
		return false
	}
}
