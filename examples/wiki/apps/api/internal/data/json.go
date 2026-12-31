package data

import "encoding/json"

func encodeJSONText(v any, empty string) string {
	return string(encodeJSONBytes(v, empty))
}

func encodeJSONBytes(v any, empty string) []byte {
	if empty == "" {
		empty = "{}"
	}
	switch x := v.(type) {
	case nil:
		return []byte(empty)
	case json.RawMessage:
		if len(x) == 0 {
			return []byte(empty)
		}
		return x
	case []string:
		if len(x) == 0 {
			return []byte("[]")
		}
		b, err := json.Marshal(x)
		if err != nil {
			return []byte("[]")
		}
		return b
	case map[string]string:
		if len(x) == 0 {
			return []byte("{}")
		}
		b, err := json.Marshal(x)
		if err != nil {
			return []byte("{}")
		}
		return b
	default:
		b, err := json.Marshal(v)
		if err != nil || len(b) == 0 || string(b) == "null" {
			return []byte(empty)
		}
		return b
	}
}

func decodeJSON(raw any, dst any) error {
	var data []byte
	switch v := raw.(type) {
	case string:
		data = []byte(v)
	case []byte:
		data = v
	case json.RawMessage:
		data = v
	default:
		return nil
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, dst)
}
