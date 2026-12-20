package engine

import (
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	maxYAMLBytes = 10 << 20
	maxYAMLDepth = 100
	maxYAMLNodes = 100_000
)

func yamlModule() map[string]interface{} {
	return map[string]interface{}{
		"parse":       yamlParse,
		"parseTable":  yamlParseTable,
		"encode":      yamlEncode,
		"encodeTable": yamlEncodeTable,
	}
}

func yamlParse(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.yaml.parse(text) requires exactly 1 argument")
	}
	text, ok := args[0].(string)
	if !ok {
		return nil, fmt.Errorf("std.yaml.parse() argument must be a string")
	}
	if len(text) > maxYAMLBytes {
		return nil, fmt.Errorf("std.yaml.parse() input exceeds the %d-byte limit", maxYAMLBytes)
	}
	decoder := yaml.NewDecoder(strings.NewReader(text))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		if err == io.EOF {
			return nil, nil
		}
		return nil, fmt.Errorf("std.yaml.parse() invalid YAML: %w", err)
	}
	if document.Kind == 0 {
		return nil, nil
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("std.yaml.parse() multiple YAML documents are not supported")
		}
		return nil, fmt.Errorf("std.yaml.parse() invalid YAML: %w", err)
	}
	seen := make(map[*yaml.Node]bool)
	nodes := 0
	value, err := decodeYAMLNode(&document, seen, 0, &nodes)
	if err != nil {
		return nil, fmt.Errorf("std.yaml.parse() %w", err)
	}
	return value, nil
}

func yamlParseTable(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.yaml.parseTable(text) requires exactly 1 argument")
	}
	text, ok := args[0].(string)
	if !ok {
		return nil, fmt.Errorf("std.yaml.parseTable() argument must be a string")
	}
	if len(text) > maxYAMLBytes {
		return nil, fmt.Errorf("std.yaml.parseTable() input exceeds the %d-byte limit", maxYAMLBytes)
	}
	decoder := yaml.NewDecoder(strings.NewReader(text))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		if err == io.EOF {
			return nil, fmt.Errorf("std.yaml.parseTable() input is empty")
		}
		return nil, fmt.Errorf("std.yaml.parseTable() invalid YAML: %w", err)
	}
	if document.Kind == 0 || len(document.Content) != 1 {
		return nil, fmt.Errorf("std.yaml.parseTable() expected one table document")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("std.yaml.parseTable() multiple YAML documents are not supported")
		}
		return nil, fmt.Errorf("std.yaml.parseTable() invalid YAML: %w", err)
	}
	root := document.Content[0]
	seen := make(map[*yaml.Node]bool)
	nodes := 0
	nodes++
	if nodes > maxYAMLNodes {
		return nil, fmt.Errorf("std.yaml.parseTable() YAML input exceeds the %d-node limit", maxYAMLNodes)
	}
	mappingNodes := []*yaml.Node{}
	valueDepth := 2
	switch root.Kind {
	case yaml.MappingNode:
		mappingNodes = append(mappingNodes, root)
	case yaml.SequenceNode:
		valueDepth = 3
		for _, row := range root.Content {
			if row.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("std.yaml.parseTable() each row must be a mapping")
			}
			mappingNodes = append(mappingNodes, row)
		}
	default:
		return nil, fmt.Errorf("std.yaml.parseTable() expected a mapping or a sequence of mappings")
	}
	headers := []string(nil)
	rows := make([]interface{}, 0, len(mappingNodes))
	for rowIndex, mapping := range mappingNodes {
		if len(mapping.Content)%2 != 0 {
			return nil, fmt.Errorf("std.yaml.parseTable() row %d has an invalid mapping", rowIndex+1)
		}
		nodes++
		if nodes > maxYAMLNodes {
			return nil, fmt.Errorf("std.yaml.parseTable() YAML input exceeds the %d-node limit", maxYAMLNodes)
		}
		rowHeaders := make([]string, 0, len(mapping.Content)/2)
		row := make(map[string]interface{}, len(mapping.Content)/2)
		for index := 0; index < len(mapping.Content); index += 2 {
			keyNode, valueNode := mapping.Content[index], mapping.Content[index+1]
			nodes++
			if nodes > maxYAMLNodes {
				return nil, fmt.Errorf("std.yaml.parseTable() YAML input exceeds the %d-node limit", maxYAMLNodes)
			}
			if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
				return nil, fmt.Errorf("std.yaml.parseTable() table headers must be strings")
			}
			if _, exists := row[keyNode.Value]; exists {
				return nil, fmt.Errorf("std.yaml.parseTable() duplicate header %q", keyNode.Value)
			}
			value, err := decodeYAMLNode(valueNode, seen, valueDepth, &nodes)
			if err != nil {
				return nil, fmt.Errorf("std.yaml.parseTable() row %d: %w", rowIndex+1, err)
			}
			rowHeaders = append(rowHeaders, keyNode.Value)
			row[keyNode.Value] = value
		}
		if rowIndex == 0 {
			headers = rowHeaders
		} else {
			if len(rowHeaders) != len(headers) {
				return nil, fmt.Errorf("std.yaml.parseTable() row %d has %d fields; expected %d", rowIndex+1, len(rowHeaders), len(headers))
			}
			for _, header := range headers {
				if _, exists := row[header]; !exists {
					return nil, fmt.Errorf("std.yaml.parseTable() row %d is missing header %q", rowIndex+1, header)
				}
			}
		}
		rows = append(rows, row)
	}
	return map[string]interface{}{
		"headers": stringArray(headers),
		"rows":    newGeatsArray(rows),
	}, nil
}

func decodeYAMLNode(node *yaml.Node, visiting map[*yaml.Node]bool, depth int, nodes *int) (interface{}, error) {
	if depth > maxYAMLDepth {
		return nil, fmt.Errorf("YAML nesting exceeds the %d-level limit", maxYAMLDepth)
	}
	(*nodes)++
	if *nodes > maxYAMLNodes {
		return nil, fmt.Errorf("YAML input exceeds the %d-node limit", maxYAMLNodes)
	}
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil, nil
		}
		if len(node.Content) != 1 {
			return nil, fmt.Errorf("invalid YAML document")
		}
		return decodeYAMLNode(node.Content[0], visiting, depth+1, nodes)
	}
	if node.Kind == yaml.AliasNode {
		if node.Alias == nil || visiting[node.Alias] {
			return nil, fmt.Errorf("cyclic YAML aliases are not supported")
		}
		visiting[node.Alias] = true
		value, err := decodeYAMLNode(node.Alias, visiting, depth+1, nodes)
		delete(visiting, node.Alias)
		return value, err
	}
	switch node.Kind {
	case yaml.ScalarNode:
		return decodeYAMLScalar(node)
	case yaml.SequenceNode:
		values := make([]interface{}, len(node.Content))
		for index, child := range node.Content {
			value, err := decodeYAMLNode(child, visiting, depth+1, nodes)
			if err != nil {
				return nil, err
			}
			values[index] = value
		}
		return newGeatsArray(values), nil
	case yaml.MappingNode:
		if len(node.Content)%2 != 0 {
			return nil, fmt.Errorf("invalid YAML mapping")
		}
		values := make(map[string]interface{}, len(node.Content)/2)
		for index := 0; index < len(node.Content); index += 2 {
			keyNode, valueNode := node.Content[index], node.Content[index+1]
			if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
				return nil, fmt.Errorf("YAML object keys must be strings")
			}
			if _, exists := values[keyNode.Value]; exists {
				return nil, fmt.Errorf("duplicate YAML key %q", keyNode.Value)
			}
			value, err := decodeYAMLNode(valueNode, visiting, depth+1, nodes)
			if err != nil {
				return nil, err
			}
			values[keyNode.Value] = value
		}
		return values, nil
	default:
		return nil, fmt.Errorf("unsupported YAML node")
	}
}

func decodeYAMLScalar(node *yaml.Node) (interface{}, error) {
	switch node.Tag {
	case "!!str":
		return node.Value, nil
	case "!!null":
		return nil, nil
	case "!!bool":
		value, err := strconv.ParseBool(node.Value)
		if err != nil {
			return nil, fmt.Errorf("invalid YAML boolean %q", node.Value)
		}
		return value, nil
	case "!!int":
		var value interface{}
		if err := node.Decode(&value); err != nil {
			return nil, fmt.Errorf("invalid YAML integer %q: %w", node.Value, err)
		}
		switch number := value.(type) {
		case int:
			return float64(number), nil
		case int64:
			return float64(number), nil
		case uint64:
			return float64(number), nil
		default:
			return nil, fmt.Errorf("unsupported YAML integer %q", node.Value)
		}
	case "!!float":
		var value float64
		if err := node.Decode(&value); err != nil {
			return nil, fmt.Errorf("invalid YAML number %q: %w", node.Value, err)
		}
		if math.IsInf(value, 0) || math.IsNaN(value) {
			return nil, fmt.Errorf("non-finite YAML numbers are not supported")
		}
		return value, nil
	default:
		return nil, fmt.Errorf("unsupported YAML scalar type %q", node.Tag)
	}
}

func yamlEncode(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.yaml.encode(value) requires exactly 1 argument")
	}
	nodes := 0
	normalized, err := normalizeYAMLValue(args[0], make(map[uintptr]bool), 0, &nodes)
	if err != nil {
		return nil, fmt.Errorf("std.yaml.encode() %w", err)
	}
	output := boundedBuffer{limit: maxYAMLBytes, label: "YAML output"}
	encoder := yaml.NewEncoder(&output)
	err = encoder.Encode(normalized)
	if err != nil {
		return nil, fmt.Errorf("std.yaml.encode() failed: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return nil, fmt.Errorf("std.yaml.encode() failed: %w", err)
	}
	return output.String(), nil
}

func yamlEncodeTable(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.yaml.encodeTable(table) requires exactly 1 argument")
	}
	headers, rows, err := dataTableParts(args[0], "std.yaml", "encodeTable")
	if err != nil {
		return nil, err
	}
	nodes := 0
	sequence := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for rowIndex, row := range rows {
		normalized, err := normalizeYAMLValue(row, make(map[uintptr]bool), 0, &nodes)
		if err != nil {
			return nil, fmt.Errorf("std.yaml.encodeTable() row %d: %w", rowIndex+1, err)
		}
		var rowNode yaml.Node
		if err := rowNode.Encode(normalized); err != nil {
			return nil, fmt.Errorf("std.yaml.encodeTable() row %d: %w", rowIndex+1, err)
		}
		if rowNode.Kind != yaml.MappingNode || len(rowNode.Content) != len(headers)*2 {
			return nil, fmt.Errorf("std.yaml.encodeTable() row %d must be a mapping", rowIndex+1)
		}
		ordered := make([]*yaml.Node, 0, len(rowNode.Content))
		for _, header := range headers {
			found := false
			for index := 0; index < len(rowNode.Content); index += 2 {
				if rowNode.Content[index].Value == header {
					ordered = append(ordered, rowNode.Content[index], rowNode.Content[index+1])
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("std.yaml.encodeTable() row %d is missing header %q", rowIndex+1, header)
			}
		}
		rowNode.Content = ordered
		sequence.Content = append(sequence.Content, &rowNode)
	}
	output := boundedBuffer{limit: maxYAMLBytes, label: "YAML output"}
	encoder := yaml.NewEncoder(&output)
	if err := encoder.Encode(sequence); err != nil {
		return nil, fmt.Errorf("std.yaml.encodeTable() failed: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return nil, fmt.Errorf("std.yaml.encodeTable() failed: %w", err)
	}
	return output.String(), nil
}

func normalizeYAMLValue(value interface{}, visiting map[uintptr]bool, depth int, nodes *int) (interface{}, error) {
	if depth > maxYAMLDepth {
		return nil, fmt.Errorf("value nesting exceeds the %d-level limit", maxYAMLDepth)
	}
	(*nodes)++
	if *nodes > maxYAMLNodes {
		return nil, fmt.Errorf("value exceeds the %d-node limit", maxYAMLNodes)
	}
	switch value := value.(type) {
	case nil, string, bool:
		return value, nil
	case float64:
		if math.IsInf(value, 0) || math.IsNaN(value) {
			return nil, fmt.Errorf("non-finite numbers are not supported")
		}
		return value, nil
	case *geatsArray:
		if value == nil {
			return nil, nil
		}
		pointer := reflect.ValueOf(value).Pointer()
		if visiting[pointer] {
			return nil, fmt.Errorf("cyclic values cannot be encoded")
		}
		visiting[pointer] = true
		defer delete(visiting, pointer)
		items := make([]interface{}, len(*value))
		for index, item := range *value {
			normalized, err := normalizeYAMLValue(item, visiting, depth+1, nodes)
			if err != nil {
				return nil, err
			}
			items[index] = normalized
		}
		return items, nil
	case []interface{}:
		items := make([]interface{}, len(value))
		for index, item := range value {
			normalized, err := normalizeYAMLValue(item, visiting, depth+1, nodes)
			if err != nil {
				return nil, err
			}
			items[index] = normalized
		}
		return items, nil
	case map[string]interface{}:
		pointer := reflect.ValueOf(value).Pointer()
		if visiting[pointer] {
			return nil, fmt.Errorf("cyclic values cannot be encoded")
		}
		visiting[pointer] = true
		defer delete(visiting, pointer)
		result := make(map[string]interface{}, len(value))
		for key, item := range value {
			normalized, err := normalizeYAMLValue(item, visiting, depth+1, nodes)
			if err != nil {
				return nil, err
			}
			result[key] = normalized
		}
		return result, nil
	default:
		return nil, fmt.Errorf("unsupported value type %T", value)
	}
}
