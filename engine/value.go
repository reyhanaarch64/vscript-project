package engine

import (
	"fmt"
	"math"
	"sync"
)

type ReturnSignal struct {
	Value    interface{}
	Position SourcePosition
}

type Function struct {
	Name     string
	Params   []string
	Body     *BlockStmt
	Closure  *Env
	Position SourcePosition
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
	}
	return true
}
func formatValue(v interface{}) string {
	switch x := v.(type) {
	case string:
		return x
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
