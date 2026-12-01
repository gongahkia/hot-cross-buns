package agent

import (
	"bytes"
	"encoding/json"
	"errors"
)

// ErrInvalidToolArguments indicates that the tool rejected its arguments before
// executing any operation. A tool may retry after supplying corrected input.
var ErrInvalidToolArguments = errors.New("invalid tool arguments")

// CanonicalToolArguments compares JSON arguments without depending on field order.
func CanonicalToolArguments(raw json.RawMessage) string {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return string(raw)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return string(raw)
	}
	return string(data)
}
