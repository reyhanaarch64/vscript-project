package engine

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

func collectionBuiltins() map[string]interface{} {
	return map[string]interface{}{
		"push": func(args []interface{}) (interface{}, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("push(array, value) requires exactly 2 arguments")
			}
			array, ok := args[0].(*geatsArray)
			if !ok || array == nil {
				return nil, fmt.Errorf("push() first argument must be an array")
			}
			*array = append(*array, args[1])
			return float64(len(*array)), nil
		},
		"pop": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("pop(array) requires exactly 1 argument")
			}
			array, ok := args[0].(*geatsArray)
			if !ok || array == nil {
				return nil, fmt.Errorf("pop() argument must be an array")
			}
			if len(*array) == 0 {
				return nil, nil
			}
			last := len(*array) - 1
			value := (*array)[last]
			(*array)[last] = nil
			*array = (*array)[:last]
			return value, nil
		},
		"contains": func(args []interface{}) (interface{}, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("contains(array, value) requires exactly 2 arguments")
			}
			values, ok := arrayValues(args[0])
			if !ok {
				return nil, fmt.Errorf("contains() first argument must be an array")
			}
			for _, value := range values {
				if valuesEqual(value, args[1]) {
					return true, nil
				}
			}
			return false, nil
		},
		"join": func(args []interface{}) (interface{}, error) {
			if len(args) < 1 || len(args) > 2 {
				return nil, fmt.Errorf("join(array, separator?) requires 1 or 2 arguments")
			}
			values, ok := arrayValues(args[0])
			if !ok {
				return nil, fmt.Errorf("join() first argument must be an array")
			}
			separator := ","
			if len(args) == 2 {
				separator = formatValue(args[1])
			}
			parts := make([]string, len(values))
			for i, value := range values {
				parts[i] = formatValue(value)
			}
			return strings.Join(parts, separator), nil
		},
		"slice": func(args []interface{}) (interface{}, error) {
			if len(args) < 2 || len(args) > 3 {
				return nil, fmt.Errorf("slice(array, start, end?) requires 2 or 3 arguments")
			}
			values, ok := arrayValues(args[0])
			if !ok {
				return nil, fmt.Errorf("slice() first argument must be an array")
			}
			start, err := sliceBound(args[1], len(values))
			if err != nil {
				return nil, fmt.Errorf("slice() start: %w", err)
			}
			end := len(values)
			if len(args) == 3 {
				end, err = sliceBound(args[2], len(values))
				if err != nil {
					return nil, fmt.Errorf("slice() end: %w", err)
				}
			}
			if end < start {
				end = start
			}
			result := make([]interface{}, end-start)
			copy(result, values[start:end])
			return newGeatsArray(result), nil
		},
		"keys": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("keys(object) requires exactly 1 argument")
			}
			object, ok := args[0].(map[string]interface{})
			if !ok || object == nil {
				return nil, fmt.Errorf("keys() argument must be an object")
			}
			names := sortedObjectKeys(object)
			values := make([]interface{}, len(names))
			for i, name := range names {
				values[i] = name
			}
			return newGeatsArray(values), nil
		},
		"values": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("values(object) requires exactly 1 argument")
			}
			object, ok := args[0].(map[string]interface{})
			if !ok || object == nil {
				return nil, fmt.Errorf("values() argument must be an object")
			}
			names := sortedObjectKeys(object)
			result := make([]interface{}, len(names))
			for i, name := range names {
				result[i] = object[name]
			}
			return newGeatsArray(result), nil
		},
		"hasKey": func(args []interface{}) (interface{}, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("hasKey(object, key) requires exactly 2 arguments")
			}
			object, ok := args[0].(map[string]interface{})
			if !ok || object == nil {
				return nil, fmt.Errorf("hasKey() first argument must be an object")
			}
			_, exists := object[formatValue(args[1])]
			return exists, nil
		},
	}
}

func sortedObjectKeys(object map[string]interface{}) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sliceBound(value interface{}, length int) (int, error) {
	if !isNumeric(value) {
		return 0, fmt.Errorf("index must be an integer")
	}
	number, err := numericValue(value)
	if err != nil || math.IsNaN(number) || math.IsInf(number, 0) || math.Trunc(number) != number {
		return 0, fmt.Errorf("index must be a finite integer")
	}
	if number < 0 {
		number += float64(length)
	}
	if number < 0 {
		return 0, nil
	}
	if number >= float64(length) {
		return length, nil
	}
	bound, ok := finiteIntFromFloat(number)
	if !ok {
		return 0, fmt.Errorf("index is outside the supported integer range")
	}
	return bound, nil
}
