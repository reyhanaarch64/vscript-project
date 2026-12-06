package engine

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

type printStream struct {
	stderr       bool
	stdout       io.Writer
	stderrOutput io.Writer
	mu           *sync.Mutex
}

func (p printStream) call(args []interface{}) (interface{}, error) {
	if p.mu != nil {
		p.mu.Lock()
		defer p.mu.Unlock()
	}
	parts := make([]string, len(args))
	for i, value := range args {
		parts[i] = formatValue(value)
	}
	writer := p.stdout
	if p.stderr {
		writer = p.stderrOutput
	}
	if writer == nil {
		writer = os.Stdout
		if p.stderr {
			writer = os.Stderr
		}
	}
	_, err := fmt.Fprintln(writer, strings.Join(parts, " "))
	return nil, err
}
