//go:build go1.27 && goexperiment.jsonv2

package reply

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
)

// encodeLimited streams data through encoding/json/v2 into a buffer that
// refuses to grow past limit, so an oversized value is never built whole.
// v1 options keep the bytes v1's json.Marshal produces (HTML escaping,
// sorted map keys, null for nil slices, MarshalJSON methods). On errLimit,
// size is how far it got.
func encodeLimited(data any, limit int) (payload []byte, size int, err error) {
	w := &limitWriter{limit: limit}
	err = jsonv2.MarshalWrite(w, data, json.DefaultOptionsV1())
	if errors.Is(err, errLimit) {
		return nil, w.buf.Len(), errLimit
	}
	if err != nil {
		return nil, 0, err
	}
	return bytes.TrimRight(w.buf.Bytes(), "\n"), w.buf.Len(), nil
}

// limitWriter keeps what is written until it would pass limit.
type limitWriter struct {
	buf   bytes.Buffer
	limit int
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.limit {
		return 0, errLimit
	}
	return w.buf.Write(p)
}
