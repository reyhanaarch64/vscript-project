package engine

import (
	"encoding/base64"
	"fmt"
)

func base64Module() map[string]interface{} {
	return map[string]interface{}{
		"encode": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("std.base64.encode(text) requires exactly 1 argument")
			}
			text, ok := args[0].(string)
			if !ok {
				return nil, fmt.Errorf("std.base64.encode() argument must be a string")
			}
			return base64.StdEncoding.EncodeToString([]byte(text)), nil
		},
		"decode": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("std.base64.decode(text) requires exactly 1 argument")
			}
			text, ok := args[0].(string)
			if !ok {
				return nil, fmt.Errorf("std.base64.decode() argument must be a string")
			}
			decoded, err := base64.StdEncoding.Strict().DecodeString(text)
			if err != nil {
				return nil, fmt.Errorf("std.base64.decode() invalid Base64: %w", err)
			}
			return string(decoded), nil
		},
	}
}
