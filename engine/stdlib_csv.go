package engine

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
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
		"parseTable":    csvParseTable,
		"castTable":     csvCastTable,
		"encode":        csvEncode,
		"encodeObjects": csvEncodeObjects,
		"encodeTable":   csvEncodeTable,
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

func csvParseTable(args []interface{}) (interface{}, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("std.csv.parseTable(text, options?) requires 1 or 2 arguments")
	}
	text, err := csvStringArgument("parseTable", 1, args[0])
	if err != nil {
		return nil, err
	}
	records, err := parseCSV(text)
	if err != nil {
		return nil, err
	}
	values := []interface{}(*records)
	if len(values) == 0 {
		table := map[string]interface{}{
			"headers": newGeatsArray(nil),
			"rows":    newGeatsArray(nil),
		}
		if len(args) == 2 {
			return csvCastTable([]interface{}{table, args[1]})
		}
		return table, nil
	}
	headers, err := csvRowStrings(values[0], "parseTable header")
	if err != nil {
		return nil, err
	}
	if err := csvValidateHeaders(headers, "std.csv.parseTable"); err != nil {
		return nil, err
	}
	rows := make([]interface{}, 0, len(values)-1)
	for rowIndex, row := range values[1:] {
		fields, err := csvRowStrings(row, fmt.Sprintf("parseTable row %d", rowIndex+2))
		if err != nil {
			return nil, err
		}
		if len(fields) != len(headers) {
			return nil, fmt.Errorf("std.csv.parseTable() row %d has %d fields; expected %d", rowIndex+2, len(fields), len(headers))
		}
		object := make(map[string]interface{}, len(headers))
		for index, header := range headers {
			object[header] = fields[index]
		}
		rows = append(rows, object)
	}
	table := map[string]interface{}{
		"headers": stringArray(headers),
		"rows":    newGeatsArray(rows),
	}
	if len(args) == 2 {
		return csvCastTable([]interface{}{table, args[1]})
	}
	return table, nil
}

func csvCastTable(args []interface{}) (interface{}, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("std.csv.castTable(table, options) requires exactly 2 arguments")
	}
	headers, rows, err := dataTableParts(args[0], "std.csv", "castTable")
	if err != nil {
		return nil, err
	}
	options, ok := args[1].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("std.csv.castTable() options must be an object")
	}
	for key := range options {
		if key != "numberColumns" {
			return nil, fmt.Errorf("std.csv.castTable() unknown option %q", key)
		}
	}
	numberColumnsValue, exists := options["numberColumns"]
	if !exists {
		return nil, fmt.Errorf("std.csv.castTable() options require numberColumns")
	}
	numberColumnValues, ok := arrayValues(numberColumnsValue)
	if !ok {
		return nil, fmt.Errorf("std.csv.castTable() numberColumns must be an array")
	}
	numberColumns := make(map[string]struct{}, len(numberColumnValues))
	for _, value := range numberColumnValues {
		column, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("std.csv.castTable() numberColumns entries must be strings")
		}
		if _, exists := numberColumns[column]; exists {
			return nil, fmt.Errorf("std.csv.castTable() duplicate number column %q", column)
		}
		numberColumns[column] = struct{}{}
	}
	headerSet := make(map[string]struct{}, len(headers))
	for _, header := range headers {
		headerSet[header] = struct{}{}
	}
	for column := range numberColumns {
		if _, exists := headerSet[column]; !exists {
			return nil, fmt.Errorf("std.csv.castTable() number column %q is not a table header", column)
		}
	}
	castRows := make([]interface{}, len(rows))
	for rowIndex, row := range rows {
		source := row.(map[string]interface{})
		casted := make(map[string]interface{}, len(headers))
		for _, header := range headers {
			value := source[header]
			if _, shouldCast := numberColumns[header]; shouldCast {
				switch number := value.(type) {
				case string:
					parsed, err := strconv.ParseFloat(number, 64)
					if err != nil || math.IsInf(parsed, 0) || math.IsNaN(parsed) {
						return nil, fmt.Errorf("std.csv.castTable() row %d column %q must be a finite number", rowIndex+1, header)
					}
					value = parsed
				case float64:
					if math.IsInf(number, 0) || math.IsNaN(number) {
						return nil, fmt.Errorf("std.csv.castTable() row %d column %q must be a finite number", rowIndex+1, header)
					}
				case float32:
					if math.IsInf(float64(number), 0) || math.IsNaN(float64(number)) {
						return nil, fmt.Errorf("std.csv.castTable() row %d column %q must be a finite number", rowIndex+1, header)
					}
				case int, int64:
				default:
					return nil, fmt.Errorf("std.csv.castTable() row %d column %q must be a number or numeric string", rowIndex+1, header)
				}
			}
			casted[header] = value
		}
		castRows[rowIndex] = casted
	}
	return map[string]interface{}{
		"headers": stringArray(headers),
		"rows":    newGeatsArray(castRows),
	}, nil
}

func csvEncodeTable(args []interface{}) (interface{}, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("std.csv.encodeTable(table) requires exactly 1 argument")
	}
	headers, rows, err := dataTableParts(args[0], "std.csv", "encodeTable")
	if err != nil {
		return nil, err
	}
	return csvEncodeObjects([]interface{}{stringArray(headers), newGeatsArray(rows)})
}

func dataTableParts(value interface{}, namespace, function string) ([]string, []interface{}, error) {
	prefix := namespace + "." + function + "()"
	table, ok := value.(map[string]interface{})
	if !ok {
		return nil, nil, fmt.Errorf("%s table must be an object", prefix)
	}
	headerValues, exists := table["headers"]
	if !exists {
		return nil, nil, fmt.Errorf("%s table is missing headers", prefix)
	}
	headerArray, ok := arrayValues(headerValues)
	if !ok {
		return nil, nil, fmt.Errorf("%s table headers must be an array", prefix)
	}
	headers := make([]string, len(headerArray))
	for index, value := range headerArray {
		header, ok := value.(string)
		if !ok {
			return nil, nil, fmt.Errorf("%s header %d must be a string", prefix, index+1)
		}
		headers[index] = header
	}
	if err := csvValidateHeaders(headers, prefix); err != nil {
		return nil, nil, err
	}
	rowValues, exists := table["rows"]
	if !exists {
		return nil, nil, fmt.Errorf("%s table is missing rows", prefix)
	}
	rows, ok := arrayValues(rowValues)
	if !ok {
		return nil, nil, fmt.Errorf("%s table rows must be an array", prefix)
	}
	if len(rows)+1 > maxCSVRows || len(headers) > maxCSVCells || len(headers) > maxCSVCells/(len(rows)+1) {
		return nil, nil, fmt.Errorf("%s table exceeds the %d-row or %d-cell limit", prefix, maxCSVRows, maxCSVCells)
	}
	for rowIndex, row := range rows {
		object, ok := row.(map[string]interface{})
		if !ok {
			return nil, nil, fmt.Errorf("%s row %d must be an object", prefix, rowIndex+1)
		}
		if len(object) != len(headers) {
			return nil, nil, fmt.Errorf("%s row %d has %d fields; expected %d", prefix, rowIndex+1, len(object), len(headers))
		}
		for _, header := range headers {
			if _, exists := object[header]; !exists {
				return nil, nil, fmt.Errorf("%s row %d is missing header %q", prefix, rowIndex+1, header)
			}
		}
	}
	return headers, rows, nil
}

func csvValidateHeaders(headers []string, function string) error {
	seen := make(map[string]struct{}, len(headers))
	for _, header := range headers {
		if _, exists := seen[header]; exists {
			return fmt.Errorf("%s() duplicate header %q", function, header)
		}
		seen[header] = struct{}{}
	}
	return nil
}

func stringArray(values []string) *geatsArray {
	items := make([]interface{}, len(values))
	for index, value := range values {
		items[index] = value
	}
	return newGeatsArray(items)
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
