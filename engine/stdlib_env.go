package engine

import (
	"fmt"
	"os"
	"time"
)

func environmentModule() map[string]interface{} {
	return map[string]interface{}{
		"get": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return nil, fmt.Errorf("std.env.get(name, fallback?) membutuhkan nama")
			}
			name := formatValue(a[0])
			if value, ok := os.LookupEnv(name); ok {
				return value, nil
			}
			if len(a) > 1 {
				return formatValue(a[1]), nil
			}
			return "", nil
		},
	}
}

func timeModule() map[string]interface{} {
	return map[string]interface{}{
		"now": func([]interface{}) (interface{}, error) { return time.Now().Unix(), nil },
	}
}
