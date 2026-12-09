//go:build go1.27 && goexperiment.jsonv2

package reply

import (
	"strings"
	"sync/atomic"
	"testing"
)

// counted marshals to a fixed 100-byte string and counts the calls.
type counted struct{ calls *atomic.Int64 }

var hundred = []byte(`"` + strings.Repeat("x", 98) + `"`)

func (c counted) MarshalJSON() ([]byte, error) {
	c.calls.Add(1)
	return hundred, nil
}

// The streaming encoder stops once the reply passes the cap: an oversized
// value is never encoded whole (the v1 fallback encodes it, then refuses).
func TestEncodeStopsAtTheLimit(t *testing.T) {
	var calls atomic.Int64
	items := make([]counted, 3*MaxBytes/100) // about three times the cap
	for i := range items {
		items[i] = counted{&calls}
	}
	got, err := EncodeCapped("1", "getConnections", CodeSuccess, items)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Refused {
		t.Fatal("an oversized value was not refused")
	}
	if n := calls.Load(); n >= int64(len(items))/2 {
		t.Fatalf("encoded %d of %d items before refusing", n, len(items))
	}
	if got.Size > MaxBytes {
		t.Fatalf("buffered %d bytes before refusing", got.Size)
	}
}
