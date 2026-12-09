// Package reply encodes the envelope an action answers with,
// {"id":…,"method":…,"data":…,"code":…}, once around the encoded data, and
// can bound its size: every byte of it is copied into a C string and again
// into the JVM, and a big reply costs both processes memory at once. Only
// list replies a consumer can page or skip are bounded; a reply the
// consumer needs whole (a profile's getConfig) is sent at any size.
package reply

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
)

const (
	// MaxBytes is the largest envelope sent. A bigger reply is replaced by
	// a TooLarge error; encoding stops as soon as it passes the limit.
	MaxBytes = 16 << 20
	// LargeBytes is the size from which a reply is logged with its method.
	LargeBytes = 1 << 20
)

// TooLarge prefixes the error that replaces a reply over MaxBytes.
const TooLarge = "too_large"

// Code values of the envelope.
const (
	CodeSuccess = 0
	CodeError   = -1
)

// Encoded is one encoded reply.
type Encoded struct {
	JSON []byte
	// Size is the size of the data payload, or, when Refused, how far
	// encoding got before it passed the limit (at least that much).
	Size int
	// Refused is true when the reply exceeded MaxBytes.
	Refused bool
}

// envelopeTail is the room the envelope needs around the data.
const envelopeTail = len(`,"data":`) + len(`,"code":-1}`)

// MaxHeadBytes bounds the encoded id and method. A longer head is refused
// with an empty id: echoing it would let the refusal itself pass MaxBytes,
// and no caller sends such an id.
const MaxHeadBytes = 1 << 10

// Encode builds the envelope for data with no bound on its size.
func Encode(id, method string, code int, data any) (Encoded, error) {
	head, err := encodeHead(id, method)
	if err != nil {
		return Encoded{}, err
	}
	payload, _, err := encodeLimited(data, math.MaxInt)
	if err != nil {
		return Encoded{}, err
	}
	return Encoded{JSON: envelope(head, code, payload), Size: len(payload)}, nil
}

// EncodeCapped builds the envelope for data, refused with a TooLarge error
// over MaxBytes. A string payload is measured before it is escaped, so an
// oversized one is refused without being copied; any other value is
// encoded into a buffer that refuses to grow past the limit, so an
// oversized one is never built whole.
func EncodeCapped(id, method string, code int, data any) (Encoded, error) {
	head, err := encodeHead(id, method)
	if err != nil {
		return Encoded{}, err
	}
	if len(head) > MaxHeadBytes {
		size := len(head)
		if head, err = encodeHead("", truncate(method, 64)); err != nil {
			return Encoded{}, err
		}
		return refuse(head, "request id/method", size)
	}
	budget := MaxBytes - len(head) - envelopeTail
	if s, ok := data.(string); ok && len(s) > budget {
		return refuse(head, method, len(s))
	}
	payload, size, err := encodeLimited(data, budget)
	if errors.Is(err, errLimit) {
		return refuse(head, method, size)
	}
	if err != nil {
		return Encoded{}, err
	}
	return Encoded{JSON: envelope(head, code, payload), Size: len(payload)}, nil
}

var errLimit = errors.New("reply over the limit")

func encodeHead(id, method string) ([]byte, error) {
	return json.Marshal(struct {
		ID     string `json:"id"`
		Method string `json:"method"`
	}{id, method})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func refuse(head []byte, method string, size int) (Encoded, error) {
	msg := fmt.Sprintf("%s: %s reply of more than %d bytes exceeds the %d-byte limit", TooLarge, method, size, MaxBytes)
	payload, err := json.Marshal(msg)
	if err != nil {
		return Encoded{}, err
	}
	return Encoded{JSON: envelope(head, CodeError, payload), Size: size, Refused: true}, nil
}

// envelope appends the already encoded payload instead of marshaling it
// again as a json.RawMessage, which would validate and copy it once more.
func envelope(head []byte, code int, payload []byte) []byte {
	out := make([]byte, 0, len(head)+len(payload)+envelopeTail)
	out = append(out, head[:len(head)-1]...)
	out = append(out, `,"data":`...)
	out = append(out, payload...)
	out = append(out, `,"code":`...)
	out = strconv.AppendInt(out, int64(code), 10)
	return append(out, '}')
}
