package engine

import (
	"fmt"
	"regexp"
)

func regexModule() map[string]interface{} {
	return map[string]interface{}{
		"match": func(args []interface{}) (interface{}, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("std.regex.match(text, pattern) requires exactly 2 arguments")
			}
			text, err := regexStringArgument("match", 1, args[0])
			if err != nil {
				return nil, err
			}
			pattern, err := regexStringArgument("match", 2, args[1])
			if err != nil {
				return nil, err
			}
			compiled, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("std.regex.match() invalid pattern: %w", err)
			}
			return compiled.MatchString(text), nil
		},
		"replace": func(args []interface{}) (interface{}, error) {
			if len(args) != 3 {
				return nil, fmt.Errorf("std.regex.replace(text, pattern, replacement) requires exactly 3 arguments")
			}
			text, err := regexStringArgument("replace", 1, args[0])
			if err != nil {
				return nil, err
			}
			pattern, err := regexStringArgument("replace", 2, args[1])
			if err != nil {
				return nil, err
			}
			replacement, err := regexStringArgument("replace", 3, args[2])
			if err != nil {
				return nil, err
			}
			compiled, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("std.regex.replace() invalid pattern: %w", err)
			}
			return compiled.ReplaceAllString(text, replacement), nil
		},
	}
}

func regexStringArgument(function string, position int, value interface{}) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("std.regex.%s() argument %d must be a string", function, position)
	}
	return text, nil
}
