package engine

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

func inputBuiltin(runtime *moduleRuntime) func([]interface{}) (interface{}, error) {
	return func(args []interface{}) (interface{}, error) {
		if len(args) > 1 {
			return nil, fmt.Errorf("input(prompt?) accepts at most 1 argument")
		}
		runtime.inputMu.Lock()
		defer runtime.inputMu.Unlock()

		if len(args) == 1 {
			runtime.outputMu.Lock()
			if _, err := fmt.Fprint(runtime.stdout, formatValue(args[0])); err != nil {
				runtime.outputMu.Unlock()
				return nil, fmt.Errorf("failed to write input prompt: %w", err)
			}
			runtime.outputMu.Unlock()
		}
		line, err := runtime.inputReader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("failed to read input: %w", err)
		}
		if errors.Is(err, io.EOF) && line == "" {
			return nil, nil
		}
		if strings.HasSuffix(line, "\n") {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
		}
		return line, nil
	}
}
