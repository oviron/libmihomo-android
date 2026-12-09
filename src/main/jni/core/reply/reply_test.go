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
		map[string]any{"proxies": []string{"a", "b"}}} {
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
	if !got.Refused || got.Size != len(big) {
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

func TestEncodeKeepsErrorCode(t *testing.T) {
	got, err := Encode("9", "updateGeoData", CodeError, "boom")
	if err != nil {
		t.Fatal(err)
	}
	if d := decode(t, got.JSON); d.Code != CodeError || string(d.Data) != `"boom"` {
		t.Fatalf("unexpected: %s", got.JSON)
	}
}
