package engine

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

const (
	maxCSVBytes = 10 << 20
	maxCSVRows  = 100_000
	maxCSVCells = 250_000
)

func csvModule() map[string]interface{} {
	return map[string]interface{}{
		"parse":         csvParse,
		"parseObjects":  csvParseObjects,
		"encode":        csvEncode,
		"encodeObjects": csvEncodeObjects,
	}
}

func csvParse(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.csv.parse(text) requires exactly 1 argument")
	}
	text, err := csvStringArgument("parse", 1, args[0])
	if err != nil {
		return nil, err
	}
	rows, err := parseCSV(text)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func csvParseObjects(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.csv.parseObjects(text) requires exactly 1 argument")
	}
	text, err := csvStringArgument("parseObjects", 1, args[0])
	if err != nil {
		return nil, err
	}
	rows, err := parseCSV(text)
	if err != nil {
		return nil, err
	}
	records := []interface{}(*rows)
	if len(records) == 0 {
		return newGeatsArray(nil), nil
	}
	headers, err := csvRowStrings(records[0], "parseObjects header")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(headers))
	for _, header := range headers {
		if _, exists := seen[header]; exists {
			return nil, fmt.Errorf("std.csv.parseObjects() duplicate header %q", header)
		}
		seen[header] = struct{}{}
	}
	result := make([]interface{}, 0, len(records)-1)
	for rowIndex, row := range records[1:] {
		values, err := csvRowStrings(row, fmt.Sprintf("parseObjects row %d", rowIndex+2))
		if err != nil {
			return nil, err
		}
		if len(values) != len(headers) {
			return nil, fmt.Errorf("std.csv.parseObjects() row %d has %d fields; expected %d", rowIndex+2, len(values), len(headers))
		}
		object := make(map[string]interface{}, len(headers))
		for index, header := range headers {
			object[header] = values[index]
		}
		result = append(result, object)
	}
	return newGeatsArray(result), nil
}

func parseCSV(text string) (*geatsArray, error) {
	if len(text) > maxCSVBytes {
		return nil, fmt.Errorf("CSV input exceeds the %d-byte limit", maxCSVBytes)
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = false
	rows := make([]interface{}, 0)
	cellCount := 0
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("invalid CSV: %w", err)
		}
		if len(rows) >= maxCSVRows || len(record) > maxCSVCells-cellCount {
			return nil, fmt.Errorf("CSV input exceeds the %d-row or %d-cell limit", maxCSVRows, maxCSVCells)
		}
		cellCount += len(record)
		values := make([]interface{}, len(record))
		for index, value := range record {
			values[index] = value
		}
		rows = append(rows, newGeatsArray(values))
	}
	return newGeatsArray(rows), nil
}

func csvEncode(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.csv.encode(rows) requires exactly 1 argument")
	}
	rows, ok := arrayValues(args[0])
	if !ok {
		return nil, fmt.Errorf("std.csv.encode() argument must be an array of rows")
	}
	records := make([][]string, len(rows))
	for rowIndex, row := range rows {
		values, ok := arrayValues(row)
		if !ok {
			return nil, fmt.Errorf("std.csv.encode() row %d must be an array", rowIndex+1)
		}
		records[rowIndex] = make([]string, len(values))
		for colIndex, value := range values {
			text, err := csvCell(value, rowIndex+1, colIndex+1)
			if err != nil {
				return nil, err
			}
			records[rowIndex][colIndex] = text
		}
	}
	return encodeCSV(records)
}

func csvEncodeObjects(args []interface{}) (interface{}, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("std.csv.encodeObjects(headers, rows) requires exactly 2 arguments")
	}
	headerValues, ok := arrayValues(args[0])
	if !ok {
		return nil, fmt.Errorf("std.csv.encodeObjects() headers must be an array")
	}
	headers := make([]string, len(headerValues))
	seen := make(map[string]struct{}, len(headerValues))
	for index, value := range headerValues {
		header, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("std.csv.encodeObjects() header %d must be a string", index+1)
		}
		if _, exists := seen[header]; exists {
			return nil, fmt.Errorf("std.csv.encodeObjects() duplicate header %q", header)
		}
		seen[header] = struct{}{}
		headers[index] = header
	}
	rows, ok := arrayValues(args[1])
	if !ok {
		return nil, fmt.Errorf("std.csv.encodeObjects() rows must be an array")
	}
	records := make([][]string, 0, len(rows)+1)
	records = append(records, headers)
	for rowIndex, row := range rows {
		object, ok := row.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("std.csv.encodeObjects() row %d must be an object", rowIndex+1)
		}
		record := make([]string, len(headers))
		for colIndex, header := range headers {
			value, exists := object[header]
			if !exists {
				return nil, fmt.Errorf("std.csv.encodeObjects() row %d is missing header %q", rowIndex+1, header)
			}
			text, err := csvCell(value, rowIndex+1, colIndex+1)
			if err != nil {
				return nil, err
			}
			record[colIndex] = text
		}
		records = append(records, record)
	}
	return encodeCSV(records)
}

func encodeCSV(records [][]string) (string, error) {
	output := boundedBuffer{limit: maxCSVBytes, label: "CSV output"}
	writer := csv.NewWriter(&output)
	for _, record := range records {
		if err := writer.Write(record); err != nil {
			return "", fmt.Errorf("failed to encode CSV: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", fmt.Errorf("failed to encode CSV: %w", err)
	}
	return output.String(), nil
}

func csvCell(value interface{}, row, column int) (string, error) {
	switch value.(type) {
	case string, float64, int, int64, float32, bool, nil:
		return formatValue(value), nil
	default:
		return "", fmt.Errorf("CSV row %d column %d must be a scalar", row, column)
	}
}

func csvStringArgument(function string, position int, value interface{}) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("std.csv.%s() argument %d must be a string", function, position)
	}
	return text, nil
}

func csvRowStrings(row interface{}, context string) ([]string, error) {
	values, ok := arrayValues(row)
	if !ok {
		return nil, fmt.Errorf("std.csv.%s must be an array", context)
	}
	result := make([]string, len(values))
	for index, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("std.csv.%s field %d must be a string", context, index+1)
		}
		result[index] = text
	}
	return result, nil
}
