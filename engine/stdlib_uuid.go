package engine

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

func uuidModule() map[string]interface{} {
	return map[string]interface{}{
		"generate": func(args []interface{}) (interface{}, error) {
			if len(args) != 0 {
				return nil, fmt.Errorf("std.uuid.generate() requires no arguments")
			}
			var value [16]byte
			if _, err := rand.Read(value[:]); err != nil {
				return nil, fmt.Errorf("std.uuid.generate() could not read random bytes: %w", err)
			}
			value[6] = (value[6] & 0x0f) | 0x40
			value[8] = (value[8] & 0x3f) | 0x80
			encoded := hex.EncodeToString(value[:])
			return encoded[:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" +
				encoded[16:20] + "-" + encoded[20:], nil
		},
	}
}
