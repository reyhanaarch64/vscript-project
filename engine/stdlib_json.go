package engine

import (
	"encoding/json"
	"fmt"
)

func jsonModule() map[string]interface{} {
	return map[string]interface{}{
		"encode": func(a []interface{}) (interface{}, error) {
			if len(a) < 1 {
				return nil, fmt.Errorf("std.json.encode(value) membutuhkan value")
			}
			encoded, err := json.Marshal(a[0])
			if err != nil {
				return nil, err
			}
			return string(encoded), nil
		},
	}
}
