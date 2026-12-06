package engine

import (
	"fmt"
	"net/url"
	"strings"
)

func urlModule() map[string]interface{} {
	return map[string]interface{}{
		"parse": func(args []interface{}) (interface{}, error) {
			if len(args) != 1 {
				return nil, fmt.Errorf("std.url.parse(value) requires exactly 1 argument")
			}
			raw, ok := args[0].(string)
			if !ok {
				return nil, fmt.Errorf("std.url.parse() argument must be a string")
			}
			parsed, err := url.Parse(raw)
			if err != nil {
				return nil, fmt.Errorf("std.url.parse() invalid URL: %w", err)
			}
			query, err := url.ParseQuery(parsed.RawQuery)
			if err != nil {
				return nil, fmt.Errorf("std.url.parse() invalid query: %w", err)
			}
			queryObject := make(map[string]interface{}, len(query))
			for key, values := range query {
				if len(values) == 1 {
					queryObject[key] = values[0]
				} else {
					items := make([]interface{}, len(values))
					for index, value := range values {
						items[index] = value
					}
					queryObject[key] = newGeatsArray(items)
				}
			}
			result := map[string]interface{}{
				"scheme":   parsed.Scheme,
				"opaque":   parsed.Opaque,
				"host":     parsed.Host,
				"hostname": parsed.Hostname(),
				"port":     parsed.Port(),
				"path":     parsed.Path,
				"rawQuery": parsed.RawQuery,
				"fragment": parsed.Fragment,
				"query":    queryObject,
			}
			if parsed.User != nil {
				result["username"] = parsed.User.Username()
				if password, ok := parsed.User.Password(); ok {
					result["password"] = password
				}
			}
			return result, nil
		},
		"resolve": func(args []interface{}) (interface{}, error) {
			if len(args) != 2 {
				return nil, fmt.Errorf("std.url.resolve(base, reference) requires exactly 2 arguments")
			}
			base, err := urlStringArgument("resolve", 1, args[0])
			if err != nil {
				return nil, err
			}
			reference, err := urlStringArgument("resolve", 2, args[1])
			if err != nil {
				return nil, err
			}
			parsedBase, err := url.Parse(base)
			if err != nil || !parsedBase.IsAbs() {
				if err == nil {
					err = fmt.Errorf("base URL must be absolute")
				}
				return nil, fmt.Errorf("std.url.resolve() invalid base URL: %w", err)
			}
			parsedReference, err := url.Parse(reference)
			if err != nil {
				return nil, fmt.Errorf("std.url.resolve() invalid reference: %w", err)
			}
			return parsedBase.ResolveReference(parsedReference).String(), nil
		},
		"queryEncode": urlQueryEncode,
		"queryDecode": urlQueryDecode,
	}
}

func urlStringArgument(function string, position int, value interface{}) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("std.url.%s() argument %d must be a string", function, position)
	}
	return text, nil
}

func urlQueryEncode(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.url.queryEncode(values) requires exactly 1 argument")
	}
	object, ok := args[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("std.url.queryEncode() argument must be an object")
	}
	values := make(url.Values, len(object))
	for key, raw := range object {
		items, ok := arrayValues(raw)
		if ok {
			for _, item := range items {
				text, err := urlQueryValue(key, item)
				if err != nil {
					return nil, err
				}
				values.Add(key, text)
			}
			continue
		}
		text, err := urlQueryValue(key, raw)
		if err != nil {
			return nil, err
		}
		values.Add(key, text)
	}
	return values.Encode(), nil
}

func urlQueryValue(key string, value interface{}) (string, error) {
	switch value := value.(type) {
	case string, float64, int, int64, float32, bool:
		return formatValue(value), nil
	case nil:
		return "", nil
	default:
		return "", fmt.Errorf("std.url.queryEncode() value for %q must be a scalar or array of scalars", key)
	}
}

func urlQueryDecode(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.url.queryDecode(text) requires exactly 1 argument")
	}
	text, err := urlStringArgument("queryDecode", 1, args[0])
	if err != nil {
		return nil, err
	}
	values, err := url.ParseQuery(strings.TrimPrefix(text, "?"))
	if err != nil {
		return nil, fmt.Errorf("std.url.queryDecode() invalid query: %w", err)
	}
	result := make(map[string]interface{}, len(values))
	for key, items := range values {
		if len(items) == 1 {
			result[key] = items[0]
			continue
		}
		array := make([]interface{}, len(items))
		for index, item := range items {
			array[index] = item
		}
		result[key] = newGeatsArray(array)
	}
	return result, nil
}
