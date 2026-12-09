// Package reply encodes the envelope an action answers with,
// {"id":…,"method":…,"data":…,"code":…}, and bounds its size: every byte
// of it is copied into a C string and again into the JVM, and a big reply
// costs both processes memory at once.
package reply

import (
	"encoding/json"
	"fmt"
	"strconv"
)

const (
	// MaxBytes is the largest data payload sent. A bigger one is replaced
	// by a TooLarge error before the envelope is built.
	MaxBytes = 16 << 20
	// LargeBytes is the size from which a reply is logged with its method.
	LargeBytes = 1 << 20
)

// TooLarge prefixes the error that replaces a payload over MaxBytes.
const TooLarge = "too_large"

// Code values of the envelope.
const (
	CodeSuccess = 0
	CodeError   = -1
)

// Encoded is one encoded reply.
type Encoded struct {
	JSON []byte
	// Size is the data payload size in bytes as produced, also when it
	// was replaced by the TooLarge error.
	Size int
	// Refused is true when the payload exceeded MaxBytes.
	Refused bool
}

// Encode builds the envelope for data. A string payload is measured before
// it is escaped, so an oversized one is refused without being copied; any
// other value has to be marshaled to know its size.
func Encode(id, method string, code int, data any) (Encoded, error) {
	if s, ok := data.(string); ok && len(s) > MaxBytes {
		return refuse(id, method, len(s))
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return Encoded{}, err
	}
	if len(payload) > MaxBytes {
		return refuse(id, method, len(payload))
	}
	out, err := envelope(id, method, code, payload)
	return Encoded{JSON: out, Size: len(payload)}, err
}

func refuse(id, method string, size int) (Encoded, error) {
	msg := fmt.Sprintf("%s: %s reply of %d bytes exceeds the %d-byte limit", TooLarge, method, size, MaxBytes)
	payload, err := json.Marshal(msg)
	if err != nil {
		return Encoded{}, err
	}
	out, err := envelope(id, method, CodeError, payload)
	return Encoded{JSON: out, Size: size, Refused: true}, err
}

// envelope appends the already encoded payload instead of marshaling it
// again as a json.RawMessage, which would validate and copy it once more.
func envelope(id, method string, code int, payload []byte) ([]byte, error) {
	head, err := json.Marshal(struct {
		ID     string `json:"id"`
		Method string `json:"method"`
	}{id, method})
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(head)+len(payload)+24)
	out = append(out, head[:len(head)-1]...)
	out = append(out, `,"data":`...)
	out = append(out, payload...)
	out = append(out, `,"code":`...)
	out = strconv.AppendInt(out, int64(code), 10)
	return append(out, '}'), nil
}
