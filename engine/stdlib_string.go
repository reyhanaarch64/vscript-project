package engine

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func stringModule() map[string]interface{} {
	return map[string]interface{}{
		"contains": func(args []interface{}) (interface{}, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("std.string.contains(text, search) requires exactly 2 arguments")
			}
			text, err := stringArgument("contains", 1, args[0])
			if err != nil {
				return nil, err
			}
			search, err := stringArgument("contains", 2, args[1])
			if err != nil {
				return nil, err
			}
			return strings.Contains(text, search), nil
		},
		"startsWith": stringPairPredicate("startsWith", strings.HasPrefix),
		"endsWith":   stringPairPredicate("endsWith", strings.HasSuffix),
		"split": func(args []interface{}) (interface{}, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("std.string.split(text, separator) requires exactly 2 arguments")
			}
			text, err := stringArgument("split", 1, args[0])
			if err != nil {
				return nil, err
			}
			separator, err := stringArgument("split", 2, args[1])
			if err != nil {
				return nil, err
			}
			var parts []string
			if separator == "" {
				parts = splitStringCodePoints(text)
			} else {
				parts = strings.Split(text, separator)
			}
			values := make([]interface{}, len(parts))
			for index, part := range parts {
				values[index] = part
			}
			return newGeatsArray(values), nil
		},
		"trim": stringUnary("trim", strings.TrimSpace),
		"replace": func(args []interface{}) (interface{}, error) {
			if len(args) != 3 {
				return nil, fmt.Errorf("std.string.replace(text, old, new) requires exactly 3 arguments")
			}
			text, err := stringArgument("replace", 1, args[0])
			if err != nil {
				return nil, err
			}
			old, err := stringArgument("replace", 2, args[1])
			if err != nil {
				return nil, err
			}
			newValue, err := stringArgument("replace", 3, args[2])
			if err != nil {
				return nil, err
			}
			return strings.ReplaceAll(text, old, newValue), nil
		},
		"lower":     stringUnary("lower", strings.ToLower),
		"upper":     stringUnary("upper", strings.ToUpper),
		"substring": substringBuiltin,
	}
}

func stringPairPredicate(name string, predicate func(string, string) bool) func([]interface{}) (interface{}, error) {
	return func(args []interface{}) (interface{}, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("std.string.%s(text, search) requires exactly 2 arguments", name)
		}
		text, err := stringArgument(name, 1, args[0])
		if err != nil {
			return nil, err
		}
		search, err := stringArgument(name, 2, args[1])
		if err != nil {
			return nil, err
		}
		return predicate(text, search), nil
	}
}

func stringUnary(name string, transform func(string) string) func([]interface{}) (interface{}, error) {
	return func(args []interface{}) (interface{}, error) {
		if len(args) != 1 {
			return nil, fmt.Errorf("std.string.%s(text) requires exactly 1 argument", name)
		}
		text, err := stringArgument(name, 1, args[0])
		if err != nil {
			return nil, err
		}
		return transform(text), nil
	}
}

func stringArgument(function string, position int, value interface{}) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("std.string.%s() argument %d must be a string", function, position)
	}
	return text, nil
}

func substringBuiltin(args []interface{}) (interface{}, error) {
	if len(args) < 2 || len(args) > 3 {
		return nil, fmt.Errorf("std.string.substring(text, start, end?) requires 2 or 3 arguments")
	}
	text, err := stringArgument("substring", 1, args[0])
	if err != nil {
		return nil, err
	}
	runes := []rune(text)
	start, err := sliceBound(args[1], len(runes))
	if err != nil {
		return nil, fmt.Errorf("std.string.substring() start: %w", err)
	}
	end := len(runes)
	if len(args) == 3 {
		end, err = sliceBound(args[2], len(runes))
		if err != nil {
			return nil, fmt.Errorf("std.string.substring() end: %w", err)
		}
	}
	if end < start {
		end = start
	}
	return string(runes[start:end]), nil
}

func splitStringCodePoints(text string) []string {
	parts := make([]string, 0, utf8.RuneCountInString(text))
	for _, value := range text {
		parts = append(parts, string(value))
	}
	return parts
}
