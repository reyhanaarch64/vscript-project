package engine

import (
	"encoding/json"
	"errors"
	"fmt"
)

func jsonModule() map[string]interface{} {
	return map[string]interface{}{
		"encode": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return nil, fmt.Errorf("std.json.encode(value) requires a value")
			}
			encoded, err := json.Marshal(a[0])
			if err != nil {
				return nil, err
			}
			return string(encoded), nil
		},
		"decode": func(a []interface{}) (interface{}, error) {
			if len(a) != 1 {
				return nil, fmt.Errorf("std.json.decode(text) requires exactly 1 argument")
			}
			text, ok := a[0].(string)
			if !ok {
				return nil, fmt.Errorf("std.json.decode() argument must be a string")
			}
			var value interface{}
			if err := json.Unmarshal([]byte(text), &value); err != nil {
				var syntaxError *json.SyntaxError
				if errors.As(err, &syntaxError) {
					return nil, fmt.Errorf("invalid JSON at byte %d: %w", syntaxError.Offset, err)
				}
				var typeError *json.UnmarshalTypeError
				if errors.As(err, &typeError) {
					return nil, fmt.Errorf("JSON value cannot be represented at byte %d: %w", typeError.Offset, err)
				}
				return nil, fmt.Errorf("invalid JSON: %w", err)
			}
			return normalizeJSONValue(value), nil
		},
	}
}

func normalizeJSONValue(value interface{}) interface{} {
	switch value := value.(type) {
	case []interface{}:
		items := make([]interface{}, len(value))
		for index, item := range value {
			items[index] = normalizeJSONValue(item)
		}
		return newGeatsArray(items)
	case map[string]interface{}:
		object := make(map[string]interface{}, len(value))
		for key, item := range value {
			object[key] = normalizeJSONValue(item)
		}
		return object
	default:
		return value
	}
}
