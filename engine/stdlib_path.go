package engine

import (
	"fmt"
	"path/filepath"
)

func pathModule() map[string]interface{} {
	return map[string]interface{}{
		"join": func(a []interface{}) (interface{}, error) {
			parts := make([]string, len(a))
			for i, value := range a {
				parts[i] = formatValue(value)
			}
			if len(parts) == 0 {
				return ".", nil
			}
			return filepath.Join(parts...), nil
		},
		"basename": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("std.path.basename(path) requires exactly 1 argument")
			}
			path, ok := args[0].(string)
			if !ok {
				return nil, fmt.Errorf("std.path.basename() argument must be a string")
			}
			return filepath.Base(path), nil
		},
	}
}
