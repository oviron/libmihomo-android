//go:build !(go1.27 && goexperiment.jsonv2)

package reply

import "encoding/json"

// encodeLimited marshals data whole and then checks its size: without
// encoding/json/v2 (before Go 1.27, or GOEXPERIMENT=nojsonv2) there is no
// streaming encoder with v1 output.
func encodeLimited(data any, limit int) (payload []byte, size int, err error) {
	payload, err = json.Marshal(data)
	if err != nil {
		return nil, 0, err
	}
	if len(payload) > limit {
		return nil, len(payload), errLimit
	}
	return payload, len(payload), nil
}
