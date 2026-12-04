package engine

import "path/filepath"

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
	}
}
