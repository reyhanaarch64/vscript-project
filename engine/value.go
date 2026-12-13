package engine

import (
	"fmt"
	"math"
	"strings"
	"sync"
)

type ReturnSignal struct {
	Value    interface{}
	Position SourcePosition
}

type Function struct {
	Name     string
	Params   []Parameter
	Body     *BlockStmt
	Closure  *Env
	Position SourcePosition
}

type geatsArray []interface{}

func newGeatsArray(values []interface{}) *geatsArray {
	array := geatsArray(values)
	return &array
}

func arrayValues(value interface{}) ([]interface{}, bool) {
	switch array := value.(type) {
	case *geatsArray:
		if array == nil {
			return nil, false
		}
		return []interface{}(*array), true
	case []interface{}:
		return array, true
	default:
		return nil, false
	}
}

func typeOfBuiltin(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("typeOf(value) requires exactly 1 argument")
	}
	switch args[0].(type) {
	case nil:
		return "null", nil
	case bool:
		return "boolean", nil
	case float64, float32, int, int64:
		return "number", nil
	case string:
		return "string", nil
	case *geatsArray, []interface{}:
		return "array", nil
	case map[string]interface{}:
		return "object", nil
	case *Function, func([]interface{}) (interface{}, error), printStream:
		return "function", nil
	case *httpServerValue, *sqliteDBValue, *sqliteTxValue:
		return "object", nil
	default:
		return nil, fmt.Errorf("typeOf() does not support value of type %T", args[0])
	}
}

type Env struct {
	mu        sync.RWMutex
	values    map[string]interface{}
	parent    *Env
	runtime   *moduleRuntime
	callStack []CallFrame
}

func NewEnv(parent *Env) *Env { return &Env{values: map[string]interface{}{}, parent: parent} }
func (e *Env) Define(name string, v interface{}) {
	e.mu.Lock()
	e.values[name] = v
	e.mu.Unlock()
}
func (e *Env) Get(name string) (interface{}, bool) {
	e.mu.RLock()
	if v, ok := e.values[name]; ok {
		e.mu.RUnlock()
		return v, true
	}
	e.mu.RUnlock()
	if e.parent != nil {
		return e.parent.Get(name)
	}
	return nil, false
}
func (e *Env) Set(name string, v interface{}) bool {
	e.mu.Lock()
	if _, ok := e.values[name]; ok {
		e.values[name] = v
		e.mu.Unlock()
		return true
	}
	e.mu.Unlock()
	if e.parent != nil {
		return e.parent.Set(name, v)
	}
	return false
}

func (e *Env) HasLocal(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, ok := e.values[name]
	return ok
}

func numericValue(v interface{}) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case int:
		return float64(x), nil
	case int64:
		return float64(x), nil
	case float32:
		return float64(x), nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	default:
		return 0, fmt.Errorf("value of type %T is not a number", v)
	}
}

func finiteIntFromFloat(value float64) (int, bool) {
	minInt := -int(^uint(0)>>1) - 1
	intLimit := -float64(minInt)
	if math.IsNaN(value) || math.IsInf(value, 0) || value < float64(minInt) || value >= intLimit {
		return 0, false
	}
	return int(value), true
}

func exactIntFromFloat(value float64) (int, bool) {
	if math.Trunc(value) != value {
		return 0, false
	}
	return finiteIntFromFloat(value)
}

func truth(v interface{}) bool {
	if v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	case *geatsArray:
		return x != nil
	}
	return true
}
func formatValue(v interface{}) string {
	return formatValueWithArrays(v, make(map[*geatsArray]bool))
}

func formatValueWithArrays(v interface{}, seen map[*geatsArray]bool) string {
	switch x := v.(type) {
	case string:
		return x
	case *geatsArray:
		if x == nil {
			return "null"
		}
		if seen[x] {
			return "[...]"
		}
		seen[x] = true
		defer delete(seen, x)
		parts := make([]string, len(*x))
		for i, value := range *x {
			parts[i] = formatValueWithArrays(value, seen)
		}
		return "[" + strings.Join(parts, " ") + "]"
	case float64:
		if math.Trunc(x) == x {
			return fmt.Sprintf("%.0f", x)
		}
		return fmt.Sprintf("%g", x)
	case nil:
		return "null"
	default:
		return fmt.Sprint(x)
	}
}
