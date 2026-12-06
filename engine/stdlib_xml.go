package engine

import (
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	maxXMLBytes = 10 << 20
	maxXMLDepth = 256
	maxXMLNodes = 100_000
)

func xmlModule() map[string]interface{} {
	return map[string]interface{}{
		"parse":  xmlParse,
		"encode": xmlEncode,
	}
}

func xmlParse(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.xml.parse(text) requires exactly 1 argument")
	}
	text, ok := args[0].(string)
	if !ok {
		return nil, fmt.Errorf("std.xml.parse() argument must be a string")
	}
	if len(text) > maxXMLBytes {
		return nil, fmt.Errorf("std.xml.parse() input exceeds the %d-byte limit", maxXMLBytes)
	}
	decoder := xml.NewDecoder(strings.NewReader(text))
	var root map[string]interface{}
	nodes := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("std.xml.parse() invalid XML: %w", err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			if root != nil {
				return nil, fmt.Errorf("std.xml.parse() XML must contain exactly one root element")
			}
			root, err = parseXMLElement(decoder, token, 1, &nodes)
			if err != nil {
				return nil, fmt.Errorf("std.xml.parse() invalid XML: %w", err)
			}
		case xml.Directive:
			return nil, fmt.Errorf("std.xml.parse() XML directives are not supported")
		case xml.CharData:
			if strings.TrimSpace(string(token)) != "" {
				return nil, fmt.Errorf("std.xml.parse() text outside the root element is not allowed")
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("std.xml.parse() XML must contain a root element")
	}
	return root, nil
}

func parseXMLElement(decoder *xml.Decoder, start xml.StartElement, depth int, nodes *int) (map[string]interface{}, error) {
	if depth > maxXMLDepth {
		return nil, fmt.Errorf("XML nesting exceeds the %d-level limit", maxXMLDepth)
	}
	if err := countXMLNode(nodes); err != nil {
		return nil, err
	}
	attributes := make(map[string]interface{}, len(start.Attr))
	for _, attribute := range start.Attr {
		key := xmlNameKey(attribute.Name)
		if _, exists := attributes[key]; exists {
			return nil, fmt.Errorf("duplicate XML attribute %q", key)
		}
		attributes[key] = attribute.Value
	}
	children := make([]interface{}, 0)
	for {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		switch token := token.(type) {
		case xml.StartElement:
			child, err := parseXMLElement(decoder, token, depth+1, nodes)
			if err != nil {
				return nil, err
			}
			children = append(children, child)
		case xml.CharData:
			if len(token) != 0 {
				if err := countXMLNode(nodes); err != nil {
					return nil, err
				}
				children = append(children, map[string]interface{}{"text": string(token)})
			}
		case xml.EndElement:
			if token.Name != start.Name {
				return nil, fmt.Errorf("unexpected closing element %q", token.Name.Local)
			}
			return map[string]interface{}{
				"name":       start.Name.Local,
				"namespace":  start.Name.Space,
				"attributes": attributes,
				"children":   newGeatsArray(children),
			}, nil
		case xml.Directive:
			return nil, fmt.Errorf("XML directives are not supported")
		}
	}
}

func countXMLNode(nodes *int) error {
	(*nodes)++
	if *nodes > maxXMLNodes {
		return fmt.Errorf("XML input exceeds the %d-node limit", maxXMLNodes)
	}
	return nil
}

func xmlNameKey(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return "{" + name.Space + "}" + name.Local
}

func xmlEncode(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.xml.encode(node) requires exactly 1 argument")
	}
	nodes := 0
	node, err := xmlValueToElement(args[0], 1, &nodes)
	if err != nil {
		return nil, fmt.Errorf("std.xml.encode() %w", err)
	}
	output := boundedBuffer{limit: maxXMLBytes, label: "XML output"}
	encoder := xml.NewEncoder(&output)
	if err := encodeXMLNode(encoder, node); err != nil {
		return nil, fmt.Errorf("std.xml.encode() failed: %w", err)
	}
	if err := encoder.Flush(); err != nil {
		return nil, fmt.Errorf("std.xml.encode() failed: %w", err)
	}
	return output.String(), nil
}

type xmlValueNode struct {
	text       *string
	name       xml.Name
	attributes []xml.Attr
	children   []xmlValueNode
}

func xmlValueToElement(value interface{}, depth int, nodes *int) (xmlValueNode, error) {
	if depth > maxXMLDepth {
		return xmlValueNode{}, fmt.Errorf("XML nesting exceeds the %d-level limit", maxXMLDepth)
	}
	if err := countXMLNode(nodes); err != nil {
		return xmlValueNode{}, err
	}
	object, ok := value.(map[string]interface{})
	if !ok {
		return xmlValueNode{}, fmt.Errorf("node must be an object")
	}
	if text, exists := object["text"]; exists {
		textValue, ok := text.(string)
		if !ok || len(object) != 1 {
			return xmlValueNode{}, fmt.Errorf("text node must contain only a string text field")
		}
		return xmlValueNode{text: &textValue}, nil
	}
	for key := range object {
		switch key {
		case "name", "namespace", "attributes", "children":
		default:
			return xmlValueNode{}, fmt.Errorf("unknown element node field %q", key)
		}
	}
	rawName, ok := object["name"].(string)
	if !ok || rawName == "" {
		return xmlValueNode{}, fmt.Errorf("element node must have a non-empty string name")
	}
	name := xml.Name{Local: rawName}
	if namespace, exists := object["namespace"]; exists {
		value, ok := namespace.(string)
		if !ok {
			return xmlValueNode{}, fmt.Errorf("element namespace must be a string")
		}
		name.Space = value
	}
	node := xmlValueNode{name: name}
	if rawAttributes, exists := object["attributes"]; exists {
		attributes, ok := rawAttributes.(map[string]interface{})
		if !ok {
			return xmlValueNode{}, fmt.Errorf("element attributes must be an object")
		}
		keys := make([]string, 0, len(attributes))
		for key := range attributes {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			value := attributes[key]
			text, ok := value.(string)
			if !ok {
				return xmlValueNode{}, fmt.Errorf("attribute %q must be a string", key)
			}
			attributeName, err := parseXMLNameKey(key)
			if err != nil {
				return xmlValueNode{}, err
			}
			node.attributes = append(node.attributes, xml.Attr{Name: attributeName, Value: text})
		}
	}
	if rawChildren, exists := object["children"]; exists {
		children, ok := arrayValues(rawChildren)
		if !ok {
			return xmlValueNode{}, fmt.Errorf("element children must be an array")
		}
		node.children = make([]xmlValueNode, len(children))
		for index, child := range children {
			converted, err := xmlValueToElement(child, depth+1, nodes)
			if err != nil {
				return xmlValueNode{}, fmt.Errorf("child %d: %w", index+1, err)
			}
			node.children[index] = converted
		}
	}
	return node, nil
}

func parseXMLNameKey(key string) (xml.Name, error) {
	if strings.HasPrefix(key, "{") {
		separator := strings.IndexByte(key, '}')
		if separator <= 1 || separator == len(key)-1 {
			return xml.Name{}, fmt.Errorf("invalid namespaced XML name %q", key)
		}
		return xml.Name{Space: key[1:separator], Local: key[separator+1:]}, nil
	}
	if key == "" {
		return xml.Name{}, fmt.Errorf("XML name must not be empty")
	}
	return xml.Name{Local: key}, nil
}

func encodeXMLNode(encoder *xml.Encoder, node xmlValueNode) error {
	if node.text != nil {
		return encoder.EncodeToken(xml.CharData([]byte(*node.text)))
	}
	start := xml.StartElement{Name: node.name, Attr: node.attributes}
	if err := encoder.EncodeToken(start); err != nil {
		return err
	}
	for _, child := range node.children {
		if err := encodeXMLNode(encoder, child); err != nil {
			return err
		}
	}
	return encoder.EncodeToken(start.End())
}
