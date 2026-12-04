package engine

import (
	"fmt"
	"math"
)

func mathModule() map[string]interface{} {
	return map[string]interface{}{
		"clamp": func(a []interface{}) (interface{}, error) {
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
		},
		"lerp": func(a []interface{}) (interface{}, error) {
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
		},
		"sin":   unaryNumberBuiltin(math.Sin),
		"cos":   unaryNumberBuiltin(math.Cos),
		"tan":   unaryNumberBuiltin(math.Tan),
		"abs":   unaryNumberBuiltin(math.Abs),
		"floor": unaryNumberBuiltin(math.Floor),
		"ceil":  unaryNumberBuiltin(math.Ceil),
		"sqrt":  unaryNumberBuiltin(math.Sqrt),
		"min":   minBuiltin,
		"max":   maxBuiltin,
	}
}

func minBuiltin(a []interface{}) (interface{}, error) {
	if len(a) == 0 {
		return nil, fmt.Errorf("min() membutuhkan minimal 1 argumen")
	}
	m, err := numericValue(a[0])
	if err != nil {
		return nil, err
	}
	for _, value := range a[1:] {
		n, err := numericValue(value)
		if err != nil {
			return nil, err
		}
		if n < m {
			m = n
		}
	}
	return m, nil
}

func maxBuiltin(a []interface{}) (interface{}, error) {
	if len(a) == 0 {
		return nil, fmt.Errorf("max() membutuhkan minimal 1 argumen")
	}
	m, err := numericValue(a[0])
	if err != nil {
		return nil, err
	}
	for _, value := range a[1:] {
		n, err := numericValue(value)
		if err != nil {
			return nil, err
		}
		if n > m {
			m = n
		}
	}
	return m, nil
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
