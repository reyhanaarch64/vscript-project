package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

type ModuleSource struct {
	ID     string
	Path   string
	Source string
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
		return ModuleSource{}, fmt.Errorf("hanya path module relatif atau absolut yang didukung: %q", specifier)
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
		return ModuleSource{}, fmt.Errorf("module harus menggunakan ekstensi .gts: %q", specifier)
	}
	path, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return ModuleSource{}, fmt.Errorf("gagal menyelesaikan path module %q: %w", specifier, err)
	}
	canonicalPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("gagal menyelesaikan module %q: %w", specifier, err)
	}
	source, err := os.ReadFile(canonicalPath)
	if err != nil {
		return ModuleSource{}, fmt.Errorf("gagal membaca module %q: %w", specifier, err)
	}
	return ModuleSource{ID: canonicalPath, Path: canonicalPath, Source: string(source)}, nil
}

type moduleRuntime struct {
	resolver ModuleResolver
	cache    map[string]map[string]interface{}
	loading  map[string]bool
	stack    []string
}

func Run(source, filename string) (err error) {
	return RunWithResolver(source, filename, FileModuleResolver{})
}

// RunWithResolver executes source using the supplied module resolution strategy.
func RunWithResolver(source, filename string, resolver ModuleResolver) (err error) {
	defer func() {
		if r := recover(); r != nil {
			switch x := r.(type) {
			case BreakSignal:
				err = fmt.Errorf("%s: break berada di luar loop", filename)
			case ContinueSignal:
				err = fmt.Errorf("%s: continue berada di luar loop", filename)
			case ReturnSignal:
				err = fmt.Errorf("%s: return berada di luar fungsi", filename)
			default:
				err = fmt.Errorf("%s: runtime panic: %v", filename, x)
			}
		}
	}()
	if resolver == nil {
		return fmt.Errorf("%s: module resolver tidak boleh nil", filename)
	}
	program, err := parseProgram(source, filename)
	if err != nil {
		return err
	}
	env := NewEnv(nil)
	registerBuiltins(env)
	env.Define("__file", filename)
	runtime := &moduleRuntime{
		resolver: resolver,
		cache:    map[string]map[string]interface{}{},
		loading:  map[string]bool{},
	}
	_, err = runtime.executeProgram(program, filename, env)
	return err
}

func parseProgram(source, filename string) (*Program, error) {
	tokens, err := NewLexer(source).Lex()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}
	program, err := NewParser(tokens).Parse()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filename, err)
	}
	return program, nil
}

func (r *moduleRuntime) executeProgram(program *Program, filename string, env *Env) (map[string]interface{}, error) {
	exports := map[string]interface{}{}
	for _, stmt := range program.Statements {
		switch s := stmt.(type) {
		case ImportStmt:
			moduleExports, err := r.loadModule(filename, s.Source)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", filename, err)
			}
			bindings := make(map[string]interface{}, len(s.Bindings))
			for _, binding := range s.Bindings {
				value, ok := moduleExports[binding.Exported]
				if !ok {
					return nil, fmt.Errorf("%s: module %q tidak mengekspor %q", filename, s.Source, binding.Exported)
				}
				if _, exists := bindings[binding.Local]; exists {
					return nil, fmt.Errorf("%s: nama import %q digunakan lebih dari sekali", filename, binding.Local)
				}
				if _, exists := env.values[binding.Local]; exists {
					return nil, fmt.Errorf("%s: nama import %q sudah dideklarasikan", filename, binding.Local)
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
				return nil, fmt.Errorf("%s: %w", filename, err)
			}
			if _, exists := exports[name]; exists {
				return nil, fmt.Errorf("%s: nama export %q dideklarasikan lebih dari sekali", filename, name)
			}
			if err := execStmt(s.Declaration, env); err != nil {
				return nil, fmt.Errorf("%s: %w", filename, err)
			}
			value, ok := env.Get(name)
			if !ok {
				return nil, fmt.Errorf("%s: deklarasi export %q tidak ditemukan", filename, name)
			}
			exports[name] = value
			continue
		}
		if err := execStmt(stmt, env); err != nil {
			return nil, fmt.Errorf("%s: %w", filename, err)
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
		return "", fmt.Errorf("export hanya mendukung deklarasi let atau function")
	}
}

func (r *moduleRuntime) loadModule(importerPath, specifier string) (map[string]interface{}, error) {
	module, err := r.resolver.Resolve(importerPath, specifier)
	if err != nil {
		return nil, err
	}
	if module.ID == "" {
		return nil, fmt.Errorf("module resolver mengembalikan id kosong untuk %q", specifier)
	}
	if exports, ok := r.cache[module.ID]; ok {
		return exports, nil
	}
	if r.loading[module.ID] {
		chain := append(append([]string{}, r.stack...), module.ID)
		return nil, fmt.Errorf("cyclic import terdeteksi: %s", strings.Join(chain, " -> "))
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
	env := NewEnv(nil)
	registerBuiltins(env)
	env.Define("__file", module.Path)
	exports, err := r.executeProgram(program, module.Path, env)
	if err != nil {
		return nil, err
	}
	r.cache[module.ID] = exports
	return exports, nil
}

func execStmt(stmt Stmt, env *Env) error {
	switch s := stmt.(type) {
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
		v, err := eval(s.Value, env)
		if err != nil {
			return err
		}
		if !env.Set(s.Name, v) {
			env.Define(s.Name, v)
		}
		return nil
	case FunctionStmt:
		env.Define(s.Name, &Function{Params: s.Params, Body: s.Body, Closure: env})
		return nil
	case ImportStmt:
		return fmt.Errorf("import hanya boleh berada di top-level")
	case ExportStmt:
		return fmt.Errorf("export hanya boleh berada di top-level")
	case BreakStmt:
		panic(BreakSignal{})
	case ContinueStmt:
		panic(ContinueSignal{})
	case ReturnStmt:
		v, err := eval(s.Value, env)
		if err != nil {
			return err
		}
		panic(ReturnSignal{v})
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
			return fmt.Errorf("batas awal for: %w", err)
		}
		endNumber, err := numericValue(endValue)
		if err != nil {
			return fmt.Errorf("batas akhir for: %w", err)
		}
		if math.IsNaN(startNumber) || math.IsInf(startNumber, 0) || math.IsNaN(endNumber) || math.IsInf(endNumber, 0) {
			return fmt.Errorf("batas for harus berupa angka finite")
		}
		start := int(startNumber)
		end := int(endNumber)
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
		return fmt.Errorf("statement tidak didukung: %T", stmt)
	}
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
	case LiteralExpr:
		return e.Value, nil
	case VariableExpr:
		if v, ok := env.Get(e.Name); ok {
			return v, nil
		}
		return nil, fmt.Errorf("variabel %q tidak ditemukan", e.Name)
	case ArrayExpr:
		out := make([]interface{}, len(e.Items))
		for i, x := range e.Items {
			v, err := eval(x, env)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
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
	case PropertyExpr:
		o, err := eval(e.Object, env)
		if err != nil {
			return nil, err
		}
		return property(o, e.Name), nil
	default:
		return nil, fmt.Errorf("ekspresi tidak didukung")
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
			return nil, fmt.Errorf("pembagian dengan nol")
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
			return nil, fmt.Errorf("modulo dengan nol")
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
			return false, fmt.Errorf("perbandingan string membutuhkan dua operand string")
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
		return false, fmt.Errorf("operator perbandingan tidak didukung")
	}
}
func evalCall(e CallExpr, env *Env) (interface{}, error) {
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
	switch fn := callee.(type) {
	case func([]interface{}) (interface{}, error):
		return fn(args)
	case printStream:
		return fn.call(args)
	case *Function:
		return callFunction(fn, args)
	default:
		return nil, fmt.Errorf("nilai yang dipanggil bukan fungsi")
	}
}

func callFunction(fn *Function, args []interface{}) (ret interface{}, err error) {
	if len(args) != len(fn.Params) {
		return nil, fmt.Errorf("fungsi menerima %d argumen, tapi %d diberikan", len(fn.Params), len(args))
	}
	child := NewEnv(fn.Closure)
	for i, p := range fn.Params {
		child.Define(p, args[i])
	}
	defer func() {
		if r := recover(); r != nil {
			switch x := r.(type) {
			case ReturnSignal:
				ret = x.Value
				err = nil
			case BreakSignal:
				ret = nil
				err = fmt.Errorf("break tidak dapat keluar dari fungsi")
			case ContinueSignal:
				ret = nil
				err = fmt.Errorf("continue tidak dapat keluar dari fungsi")
			default:
				panic(r)
			}
		}
	}()
	err = execBlock(fn.Body, child)
	return nil, err
}
func property(v interface{}, name string) interface{} {
	switch x := v.(type) {
	case printStream:
		switch name {
		case "out":
			return printStream{}
		case "err":
			return printStream{stderr: true}
		}
	case map[string]interface{}:
		if value, ok := x[name]; ok {
			return value
		}
		if strings.EqualFold(name, "length") {
			return float64(len(x))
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

func registerBuiltins(env *Env) {
	env.Define("clamp", func(a []interface{}) (interface{}, error) {
		if len(a) < 3 {
			return nil, fmt.Errorf("clamp(value, min, max) membutuhkan 3 argumen")
		}
		v, err := numericValue(a[0])
		if err != nil {
			return nil, err
		}
		lo, err := numericValue(a[1])
		if err != nil {
			return nil, err
		}
		hi, err := numericValue(a[2])
		if err != nil {
			return nil, err
		}
		if v < lo {
			return lo, nil
		}
		if v > hi {
			return hi, nil
		}
		return v, nil
	})
	env.Define("lerp", func(a []interface{}) (interface{}, error) {
		if len(a) < 3 {
			return nil, fmt.Errorf("lerp(a, b, t) membutuhkan 3 argumen")
		}
		start, err := numericValue(a[0])
		if err != nil {
			return nil, err
		}
		end, err := numericValue(a[1])
		if err != nil {
			return nil, err
		}
		t, err := numericValue(a[2])
		if err != nil {
			return nil, err
		}
		return start + (end-start)*t, nil
	})
	env.Define("env", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return nil, fmt.Errorf("env(name, fallback?) membutuhkan nama")
		}
		name := formatValue(a[0])
		value, ok := os.LookupEnv(name)
		if ok {
			return value, nil
		}
		if len(a) > 1 {
			return formatValue(a[1]), nil
		}
		return "", nil
	})
	env.Define("print", printStream{})
	env.Define("sin", unaryNumberBuiltin(math.Sin))
	env.Define("cos", unaryNumberBuiltin(math.Cos))
	env.Define("tan", unaryNumberBuiltin(math.Tan))
	env.Define("abs", unaryNumberBuiltin(math.Abs))
	env.Define("floor", unaryNumberBuiltin(math.Floor))
	env.Define("ceil", unaryNumberBuiltin(math.Ceil))
	env.Define("sqrt", unaryNumberBuiltin(math.Sqrt))
	env.Define("min", func(a []interface{}) (interface{}, error) {
		if len(a) == 0 {
			return nil, fmt.Errorf("min() membutuhkan minimal 1 argumen")
		}
		m, err := numericValue(a[0])
		if err != nil {
			return nil, err
		}
		for _, v := range a[1:] {
			n, err := numericValue(v)
			if err != nil {
				return nil, err
			}
			if n < m {
				m = n
			}
		}
		return m, nil
	})
	env.Define("max", func(a []interface{}) (interface{}, error) {
		if len(a) == 0 {
			return nil, fmt.Errorf("max() membutuhkan minimal 1 argumen")
		}
		m, err := numericValue(a[0])
		if err != nil {
			return nil, err
		}
		for _, v := range a[1:] {
			n, err := numericValue(v)
			if err != nil {
				return nil, err
			}
			if n > m {
				m = n
			}
		}
		return m, nil
	})
	env.Define("readFile", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return nil, fmt.Errorf("readFile(path) membutuhkan path")
		}
		b, e := os.ReadFile(formatValue(a[0]))
		if e != nil {
			return nil, e
		}
		return string(b), nil
	})
	env.Define("writeFile", func(a []interface{}) (interface{}, error) {
		if len(a) < 2 {
			return nil, fmt.Errorf("writeFile(path, data) membutuhkan 2 argumen")
		}
		p := formatValue(a[0])
		dir := filepath.Dir(p)
		if dir != "." {
			if e := os.MkdirAll(dir, 0755); e != nil {
				return nil, e
			}
		}
		return nil, os.WriteFile(p, []byte(formatValue(a[1])), 0644)
	})
	env.Define("exists", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return false, fmt.Errorf("exists(path) membutuhkan path")
		}
		_, e := os.Stat(formatValue(a[0]))
		return e == nil, nil
	})
	env.Define("isFile", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return false, fmt.Errorf("isFile(path) membutuhkan path")
		}
		st, e := os.Stat(formatValue(a[0]))
		if e != nil {
			return false, nil
		}
		return !st.IsDir(), nil
	})
	env.Define("isDir", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return false, fmt.Errorf("isDir(path) membutuhkan path")
		}
		st, e := os.Stat(formatValue(a[0]))
		if e != nil {
			return false, nil
		}
		return st.IsDir(), nil
	})
	env.Define("fileSize", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return nil, fmt.Errorf("fileSize(path) membutuhkan path")
		}
		st, e := os.Stat(formatValue(a[0]))
		if e != nil {
			return nil, e
		}
		return float64(st.Size()), nil
	})
	env.Define("mkdir", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return nil, fmt.Errorf("mkdir(path) membutuhkan path")
		}
		return nil, os.MkdirAll(formatValue(a[0]), 0755)
	})
	env.Define("remove", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return nil, fmt.Errorf("remove(path) membutuhkan path")
		}
		return nil, os.RemoveAll(formatValue(a[0]))
	})
	env.Define("copyFile", func(a []interface{}) (interface{}, error) {
		if len(a) < 2 {
			return nil, fmt.Errorf("copyFile(src, dst) membutuhkan 2 argumen")
		}
		src, dst := formatValue(a[0]), formatValue(a[1])
		b, e := os.ReadFile(src)
		if e != nil {
			return nil, e
		}
		dir := filepath.Dir(dst)
		if dir != "." {
			if e = os.MkdirAll(dir, 0755); e != nil {
				return nil, e
			}
		}
		return nil, os.WriteFile(dst, b, 0644)
	})
	env.Define("moveFile", func(a []interface{}) (interface{}, error) {
		if len(a) < 2 {
			return nil, fmt.Errorf("moveFile(src, dst) membutuhkan 2 argumen")
		}
		dir := filepath.Dir(formatValue(a[1]))
		if dir != "." {
			if e := os.MkdirAll(dir, 0755); e != nil {
				return nil, e
			}
		}
		return nil, os.Rename(formatValue(a[0]), formatValue(a[1]))
	})
	env.Define("listDir", func(a []interface{}) (interface{}, error) {
		path := "."
		if len(a) > 0 {
			path = formatValue(a[0])
		}
		entries, e := os.ReadDir(path)
		if e != nil {
			return nil, e
		}
		out := make([]interface{}, len(entries))
		for i, entry := range entries {
			out[i] = map[string]interface{}{"name": entry.Name(), "dir": entry.IsDir()}
		}
		return out, nil
	})
	env.Define("pathJoin", func(a []interface{}) (interface{}, error) {
		parts := make([]string, len(a))
		for i, v := range a {
			parts[i] = formatValue(v)
		}
		if len(parts) == 0 {
			return ".", nil
		}
		return filepath.Join(parts...), nil
	})
	env.Define("json", func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return nil, fmt.Errorf("json(value) membutuhkan value")
		}
		b, e := json.Marshal(a[0])
		if e != nil {
			return nil, e
		}
		return string(b), nil
	})
	env.Define("HttpReq", httpReq)
	env.Define("now", func(a []interface{}) (interface{}, error) { return time.Now().Unix(), nil })
}

type printStream struct {
	stderr bool
}

func (p printStream) call(args []interface{}) (interface{}, error) {
	parts := make([]string, len(args))
	for i, value := range args {
		parts[i] = formatValue(value)
	}
	writer := os.Stdout
	if p.stderr {
		writer = os.Stderr
	}
	_, err := fmt.Fprintln(writer, strings.Join(parts, " "))
	return nil, err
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

func unaryNumberBuiltin(fn func(float64) float64) func([]interface{}) (interface{}, error) {
	return func(a []interface{}) (interface{}, error) {
		if len(a) < 1 {
			return nil, fmt.Errorf("fungsi membutuhkan 1 argumen")
		}
		n, err := numericValue(a[0])
		if err != nil {
			return nil, err
		}
		return fn(n), nil
	}
}

func httpReq(a []interface{}) (interface{}, error) {
	if len(a) < 2 {
		return nil, fmt.Errorf("HttpReq(method, url, body?, headers?) membutuhkan minimal 2 argumen")
	}
	method := strings.ToUpper(formatValue(a[0]))
	url := formatValue(a[1])
	var bodyBytes []byte
	contentType := ""
	if len(a) > 2 && a[2] != nil {
		switch a[2].(type) {
		case map[string]interface{}, []interface{}:
			b, e := json.Marshal(a[2])
			if e != nil {
				return nil, e
			}
			bodyBytes, contentType = b, "application/json"
		default:
			bodyBytes = []byte(formatValue(a[2]))
		}
	}
	req, e := http.NewRequest(method, url, bytes.NewReader(bodyBytes))
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "geats/0.1.0")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if len(a) > 3 {
		if headers, ok := a[3].(map[string]interface{}); ok {
			for key, value := range headers {
				req.Header.Set(key, formatValue(value))
			}
		}
	}
	if bodyBytes != nil && req.Header.Get("Content-Type") == "" && method != "GET" && method != "HEAD" {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, e := (&http.Client{Timeout: 60 * time.Second}).Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	buf := new(bytes.Buffer)
	if _, e = buf.ReadFrom(res.Body); e != nil {
		return nil, e
	}
	headers := map[string]interface{}{}
	for k, values := range res.Header {
		if len(values) > 0 {
			headers[strings.ToLower(k)] = values[0]
		}
	}
	return map[string]interface{}{
		"status":  float64(res.StatusCode),
		"body":    buf.String(),
		"ok":      res.StatusCode >= 200 && res.StatusCode < 300,
		"headers": headers,
	}, nil
}
