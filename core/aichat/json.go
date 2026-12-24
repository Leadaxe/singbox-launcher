package aichat

import (
	"bytes"
	"encoding/json"
	"io"
	"unicode/utf8"
)

// marshalText — JSON without HTML escaping: secrets are searched for in the
// text, and `&` written as \u0026 would hide one.
func marshalText(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return []byte("null")
	}
	return bytes.TrimRight(b.Bytes(), "\n")
}

// decodeJSON — one JSON document; numbers keep their spelling.
func decodeJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errTrailingData
	}
	return v, nil
}

type constError string

func (e constError) Error() string { return string(e) }

const errTrailingData = constError("trailing data after the JSON document")

// quoteBody — s as it looks inside a JSON string, without the quotes.
func quoteBody(s string) string {
	q := marshalText(s)
	return string(q[1 : len(q)-1])
}

// quoteBodyHTML — the same with the HTML escaping of encoding/json defaults.
func quoteBodyHTML(s string) string {
	q, err := json.Marshal(s)
	if err != nil {
		return s
	}
	return string(q[1 : len(q)-1])
}

// textOrBinary — an answer body for the model: JSON is parsed, a text stays a
// text, anything else is only its size (there is no way to look for keys in it).
func textOrBinary(b []byte) any {
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return map[string]any{"binary": true, "size": len(b)}
	}
	if len(b) == 0 {
		return nil
	}
	if v, err := decodeJSON(b); err == nil {
		return v
	}
	return string(b)
}
