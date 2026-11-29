package evidencepurge

import "encoding/json"

func jsonValue(raw []byte) any {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return v
}
