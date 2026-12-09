package reply

import (
	"encoding/json"
	"strings"
	"testing"
)

type decoded struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Data   json.RawMessage `json:"data"`
	Code   int             `json:"code"`
}

func decode(t *testing.T, raw []byte) decoded {
	t.Helper()
	var d decoded
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("envelope is not JSON: %v\n%s", err, raw)
	}
	return d
}

// The envelope must stay byte-compatible with marshaling the old
// ActionResult struct, which consumers parse.
func TestEncodeMatchesTheOldEnvelope(t *testing.T) {
	type old struct {
		ID     string `json:"id"`
		Method string `json:"method"`
		Data   any    `json:"data"`
		Code   int    `json:"code"`
	}
	for _, data := range []any{"", "a \"quoted\" <tag>", true, 42, nil,
		map[string]any{"proxies": []string{"a", "b"}}, map[string]int{"b": 2, "a": 1},
		[]string(nil), map[string]any(nil), struct {
			A []int  `json:"a"`
			B string `json:"b,omitempty"`
		}{}, json.RawMessage(`{"x":1}`), []byte("bytes")} {
		got, err := Encode("id-1", "getProxies", CodeSuccess, data)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(old{"id-1", "getProxies", data, CodeSuccess})
		if string(got.JSON) != string(want) {
			t.Fatalf("Encode(%v)\n got %s\nwant %s", data, got.JSON, want)
		}
	}
}

func TestEncodeRefusesOversizedString(t *testing.T) {
	big := strings.Repeat("x", MaxBytes+1)
	got, err := Encode("7", "getConfig", CodeSuccess, big)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Refused || got.Size != len(big) || len(got.JSON) > MaxBytes {
		t.Fatalf("Refused=%v Size=%d", got.Refused, got.Size)
	}
	d := decode(t, got.JSON)
	var msg string
	_ = json.Unmarshal(d.Data, &msg)
	if d.Code != CodeError || d.ID != "7" || !strings.HasPrefix(msg, TooLarge+": getConfig") {
		t.Fatalf("unexpected refusal: %s", got.JSON)
	}
}

func TestEncodeRefusesOversizedValue(t *testing.T) {
	list := make([]string, MaxBytes/8)
	for i := range list {
		list[i] = "abcdefgh"
	}
	got, err := Encode("8", "getConnections", CodeSuccess, list)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Refused || decode(t, got.JSON).Code != CodeError {
		t.Fatalf("oversized value not refused: Refused=%v", got.Refused)
	}
}

// The cap covers the whole envelope, not only the data: data that fits
// alone but not with a long id is refused too.
func TestEncodeCapsTheWholeEnvelope(t *testing.T) {
	id := strings.Repeat("i", 1024)
	data := strings.Repeat("x", MaxBytes-512)
	got, err := Encode(id, "getProxies", CodeSuccess, data)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Refused || len(got.JSON) > MaxBytes {
		t.Fatalf("Refused=%v len=%d", got.Refused, len(got.JSON))
	}
	fits := strings.Repeat("x", MaxBytes-4096)
	if got, _ := Encode("1", "getProxies", CodeSuccess, fits); got.Refused || len(got.JSON) > MaxBytes {
		t.Fatalf("a reply under the limit: Refused=%v len=%d", got.Refused, len(got.JSON))
	}
}

// A huge id cannot carry the refusal past the cap.
func TestEncodeCapsTheHead(t *testing.T) {
	got, err := Encode(strings.Repeat("i", MaxBytes), "getConfig", CodeSuccess, "small")
	if err != nil {
		t.Fatal(err)
	}
	d := decode(t, got.JSON)
	if !got.Refused || d.Code != CodeError || d.ID != "" || len(got.JSON) > MaxHeadBytes+512 {
		t.Fatalf("Refused=%v code=%d id=%q len=%d", got.Refused, d.Code, d.ID, len(got.JSON))
	}
	if !strings.Contains(string(d.Data), TooLarge) {
		t.Fatalf("refusal = %s", d.Data)
	}
}

func TestEncodeKeepsErrorCode(t *testing.T) {
	got, err := Encode("9", "updateGeoData", CodeError, "boom")
	if err != nil {
		t.Fatal(err)
	}
	if d := decode(t, got.JSON); d.Code != CodeError || string(d.Data) != `"boom"` {
		t.Fatalf("unexpected: %s", got.JSON)
	}
}
