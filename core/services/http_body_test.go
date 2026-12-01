package services

import "testing"

func TestIsBinaryBody(t *testing.T) {
	cases := []struct {
		name      string
		ct        string
		body      []byte
		truncated bool
		want      bool
	}{
		{"plain text", "text/plain", []byte("hello"), false, false},
		{"json with charset", "application/json; charset=utf-8", []byte(`{"a":1}`), false, false},
		{"no content type", "", []byte("ip=1.2.3.4"), false, false},
		{"image", "image/png", []byte("\x89PNG"), false, true},
		{"nul byte", "text/html", []byte("a\x00b"), false, true},
		{"invalid utf8", "text/plain", []byte{0xff, 0xfe, 'a'}, false, true},
		{"cut multibyte tail", "text/plain", []byte("при")[:5], true, false},
		{"cut multibyte not truncated", "text/plain", []byte("при")[:5], false, true},
	}
	for _, c := range cases {
		if got := IsBinaryBody(c.ct, c.body, c.truncated); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
