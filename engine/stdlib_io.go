package engine

import (
	"fmt"
	"os"
	"strings"
)

type printStream struct {
	stderr bool
}

func (p printStream) call(args []interface{}) (interface{}, error) {
	parts := make([]string, len(args))
	for i, value := range args {
		parts[i] = formatValue(value)
	}
	writer := os.Stdout
	if p.stderr {
		writer = os.Stderr
	}
	_, err := fmt.Fprintln(writer, strings.Join(parts, " "))
	return nil, err
}

func ioModule() map[string]interface{} {
	return map[string]interface{}{
		"print": printStream{},
	}
}
