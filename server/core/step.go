package core

import (
	"bytes"
	"encoding/json"
	"strings"
)

// Step names a call's step: the tool and the first word of its first argument as written
// in the call's own bytes (TP-07).
func Step(name string, input []byte) string {
	var m map[string]json.RawMessage
	if json.Unmarshal(input, &m) != nil {
		return name
	}
	dec := json.NewDecoder(bytes.NewReader(input))
	dec.Token()
	if tok, err := dec.Token(); err == nil {
		if k, ok := tok.(string); ok {
			var v any
			json.Unmarshal(m[k], &v)
			if s, ok := v.(string); ok {
				if f := strings.Fields(s); len(f) > 0 {
					return name + " " + f[0]
				}
			}
		}
	}
	return name
}
