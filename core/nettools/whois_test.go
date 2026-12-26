package nettools

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeWhois — a WHOIS server on its own port; answers by the first line.
func fakeWhois(t *testing.T, answer func(query string) string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				line, _ := bufio.NewReader(c).ReadString('\n')
				_, _ = c.Write([]byte(answer(strings.TrimSpace(line))))
			}()
		}
	}()
	return ln.Addr().String()
}

// TestWhois — RDAP first; a zone without it goes to WHOIS; a free name is an
// answer, not a failure; a hidden owner is "not known".
func TestWhois(t *testing.T) {
	mux := http.NewServeMux()
	site := httptest.NewServer(mux)
	defer site.Close()
	page := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	}
	page("/dns.json", `{"services":[[["com","net"],["`+site.URL+`/reg/"]]]}`)
	page("/ipv4.json", `{"services":[[["8.0.0.0/8"],["http://127.0.0.1:1/"]],[["8.8.0.0/16"],["`+site.URL+`/reg"]]]}`)
	page("/reg/domain/example.com", `{"status":["active"],"nameservers":[{"ldhName":"NS1.EXAMPLE.COM"}],
		"events":[{"eventAction":"registration","eventDate":"1995-08-14T04:00:00Z"},{"eventAction":"expiration","eventDate":"2027-08-13T04:00:00Z"}],
		"entities":[{"roles":["registrar"],"vcardArray":["vcard",[["version",{},"text","4.0"],["fn",{},"text","Registrar Inc."]]]},
			{"roles":["registrant"],"vcardArray":["vcard",[["fn",{},"text","REDACTED FOR PRIVACY"]]]}]}`)
	page("/reg/ip/8.8.8.8", `{"name":"GOGL","startAddress":"8.8.8.0","endAddress":"8.8.8.255","country":"us",
		"entities":[{"roles":["registrant"],"vcardArray":["vcard",[["fn",{},"text","Google LLC"]]]}]}`)

	registry := fakeWhois(t, func(q string) string {
		if q == "example.ru" {
			return "% terms\r\ndomain:        EXAMPLE.RU\r\nnserver:       ns1.example.ru.\r\nnserver:       ns2.example.ru. 192.0.2.1\r\n" +
				"state:         REGISTERED, DELEGATED, VERIFIED\r\norg:           Example JSC\r\nregistrar:     REG-RU\r\n" +
				"created:       2001-02-03T00:00:00Z\r\npaid-till:     2027-02-03T00:00:00Z\r\n"
		}
		if q == "bare.ru" {
			return "Domain: bare.ru\r\nStatus: connect\r\n"
		}
		return "No entries found for the selected source(s).\r\n"
	})
	root := fakeWhois(t, func(q string) string {
		if q == "ru" {
			return "refer:        " + registry + "\n"
		}
		return "% nothing\n"
	})
	w := Whois{bootstrap: site.URL + "/", root: root, client: site.Client()}

	view := func(text string) string {
		target, err := ParseTarget(text)
		if err != nil {
			t.Fatal(err)
		}
		r := w.Run(context.Background(), target)
		r.Server = ""
		b, _ := json.Marshal(r)
		return string(b)
	}
	for text, want := range map[string]string{
		"www.example.com": `{"outcome":"ok","kind":"domain","target":"example.com","source":"rdap","server":"","owner":null,"registered":true,"registrar":"Registrar Inc.","created":"1995-08-14","updated":null,"expires":"2027-08-13","name_servers":["ns1.example.com"],"status":["active"],"error":""}`,
		"free.com":        `{"outcome":"ok","kind":"domain","target":"free.com","source":"rdap","server":"","owner":null,"registered":false,"registrar":null,"created":null,"updated":null,"expires":null,"name_servers":[],"status":[],"error":""}`,
		"a.b.example.ru":  `{"outcome":"ok","kind":"domain","target":"example.ru","source":"whois","server":"","owner":"Example JSC","registered":true,"registrar":"REG-RU","created":"2001-02-03","updated":null,"expires":"2027-02-03","name_servers":["ns1.example.ru","ns2.example.ru"],"status":["REGISTERED","DELEGATED","VERIFIED"],"error":""}`,
		"bare.ru":         `{"outcome":"ok","kind":"domain","target":"bare.ru","source":"whois","server":"","owner":null,"registered":true,"registrar":null,"created":null,"updated":null,"expires":null,"name_servers":[],"status":["connect"],"error":""}`,
		"free.ru":         `{"outcome":"ok","kind":"domain","target":"free.ru","source":"whois","server":"","owner":null,"registered":false,"registrar":null,"created":null,"updated":null,"expires":null,"name_servers":[],"status":[],"error":""}`,
		"8.8.8.8":         `{"outcome":"ok","kind":"ip","target":"8.8.8.8","source":"rdap","server":"","owner":"Google LLC","network":"GOGL","range":"8.8.8.0 - 8.8.8.255","country":"US","error":""}`,
	} {
		if got := view(text); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", text, got, want)
		}
	}
	for _, text := range []string{"site.zone-without-registry", "192.168.1.1"} {
		if got := view(text); !strings.Contains(got, `"outcome":"failed"`) || strings.Contains(got, `"error":""`) {
			t.Errorf("%s: %s", text, got)
		}
	}
}
