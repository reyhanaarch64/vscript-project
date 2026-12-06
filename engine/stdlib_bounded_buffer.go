package engine

import (
	"bytes"
	"fmt"
)

type boundedBuffer struct {
	bytes.Buffer
	limit int
	label string
}

func (buffer *boundedBuffer) Write(value []byte) (int, error) {
	if len(value) > buffer.limit-buffer.Len() {
		return 0, fmt.Errorf("%s exceeds the %d-byte limit", buffer.label, buffer.limit)
	}
	return buffer.Buffer.Write(value)
}
