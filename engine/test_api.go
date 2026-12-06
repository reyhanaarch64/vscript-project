package engine

import "fmt"

func assertBuiltin(args []interface{}) (interface{}, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, fmt.Errorf("assert(condition, message?) requires 1 or 2 arguments")
	}
	if truth(args[0]) {
		return true, nil
	}
	message := "assertion failed"
	if len(args) == 2 {
		message += ": " + formatValue(args[1])
	}
	return nil, fmt.Errorf("%s", message)
}
