package engine

import (
	"fmt"
	"math"
)

type ReturnSignal struct{ Value interface{} }

type Function struct {
	Params  []string
	Body    *BlockStmt
	Closure *Env
}

type Env struct {
	values map[string]interface{}
	parent *Env
}

func NewEnv(parent *Env) *Env                    { return &Env{values: map[string]interface{}{}, parent: parent} }
func (e *Env) Define(name string, v interface{}) { e.values[name] = v }
func (e *Env) Get(name string) (interface{}, bool) {
	if v, ok := e.values[name]; ok {
		return v, true
	}
	if e.parent != nil {
		return e.parent.Get(name)
	}
	return nil, false
}
func (e *Env) Set(name string, v interface{}) bool {
	if _, ok := e.values[name]; ok {
		e.values[name] = v
		return true
	}
	if e.parent != nil {
		return e.parent.Set(name, v)
	}
	return false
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
		return 0, fmt.Errorf("nilai bertipe %T bukan angka", v)
	}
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
