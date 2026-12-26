package corereject

import "testing"

// TestParseChainForm — отказ, который ядро пишет о цепочке, называет цепочку:
// только в начале отказа и только цепочку отправленного конфига.
func TestParseChainForm(t *testing.T) {
	sent := SentConfigFromJSON([]byte(`{"outbounds":[{"tag":"q-ss","type":"shadowsocks"},{"tag":"c9","type":"chain"},{"tag":"c9: position 1","type":"chain"},{"tag":"endpoint[q-ss]: b","type":"chain"}]}`))
	tags := map[string]bool{"q-ss": true, "c9": true, "c9: position 1": true, "endpoint[q-ss]: b": true}
	for _, c := range []struct{ line, tag, text string }{
		{"WARN[0000] old\nFATAL[0000] create service: chain c9: position 0: outbound not found: x", "c9", "position 0: outbound not found: x"},
		{"start or reload service: chain c9: at least 2 outbounds required", "c9", "at least 2 outbounds required"},
		// Самый длинный тег из подходящих.
		{"chain c9: position 1: q-ss: decode shadowsocks options: bad", "c9: position 1", "q-ss: decode shadowsocks options: bad"},
		{"FATAL[0000] chain endpoint[q-ss]: b: bad", "endpoint[q-ss]: b", "bad"},
		// Не цепочка, не наша, не в начале.
		{"FATAL[0000] chain q-ss: bad", "", ""},
		{"FATAL[0000] chain ghost: position 1: c9: bad", "", ""},
		{"FATAL[0000] initialize outbound[0] shadowsocks[q-ss]: chain c9: bad", "q-ss", "chain c9: bad"},
		{"FATAL[0000] http_client[x]: chain c9: bad", "", ""},
	} {
		r, ok := ParseSent(c.line, TagsOf(tags), sent)
		if ok != (c.tag != "") || r.Tag != c.tag || r.Text != c.text {
			t.Errorf("%q: %+v, %v", c.line, r, ok)
		}
	}
}
