package business

import (
	"strings"
	"testing"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/linkmap"
	"singbox-launcher/core/config/subscription"
)

// TestValidateParserConfig tests ValidateParserConfig function
func TestValidateParserConfig(t *testing.T) {
	tests := []struct {
		name        string
		config      *config.ParserConfig
		expectError bool
	}{
		{
			name: "Valid ParserConfig",
			config: &config.ParserConfig{
				ParserConfig: struct {
					Version   int                  `json:"version,omitempty"`
					Proxies   []config.ProxySource `json:"proxies"`
					Outbounds []config.Direction   `json:"outbounds"`
					Parser    struct {
						Reload      string `json:"reload,omitempty"`
						LastUpdated string `json:"last_updated,omitempty"`
					} `json:"parser,omitempty"`
				}{
					Version: 2,
					Proxies: []config.ProxySource{
						{
							Source:      "https://example.com/subscription",
							Connections: []string{"vless://uuid@server:443"},
						},
					},
					Outbounds: []config.Direction{
						{
							Tag:  "proxy-out",
							Type: "selector",
						},
					},
				},
			},
			expectError: false,
		},
		{
			name:        "Nil ParserConfig",
			config:      nil,
			expectError: true,
		},
		{
			name: "ParserConfig with nil Proxies",
			config: &config.ParserConfig{
				ParserConfig: struct {
					Version   int                  `json:"version,omitempty"`
					Proxies   []config.ProxySource `json:"proxies"`
					Outbounds []config.Direction   `json:"outbounds"`
					Parser    struct {
						Reload      string `json:"reload,omitempty"`
						LastUpdated string `json:"last_updated,omitempty"`
					} `json:"parser,omitempty"`
				}{
					Proxies: nil,
				},
			},
			expectError: true,
		},
		{
			name: "ParserConfig with invalid URL",
			config: &config.ParserConfig{
				ParserConfig: struct {
					Version   int                  `json:"version,omitempty"`
					Proxies   []config.ProxySource `json:"proxies"`
					Outbounds []config.Direction   `json:"outbounds"`
					Parser    struct {
						Reload      string `json:"reload,omitempty"`
						LastUpdated string `json:"last_updated,omitempty"`
					} `json:"parser,omitempty"`
				}{
					Proxies: []config.ProxySource{
						{
							Source: "invalid-url",
						},
					},
				},
			},
			expectError: true,
		},
		{
			name: "ParserConfig with invalid URI",
			config: &config.ParserConfig{
				ParserConfig: struct {
					Version   int                  `json:"version,omitempty"`
					Proxies   []config.ProxySource `json:"proxies"`
					Outbounds []config.Direction   `json:"outbounds"`
					Parser    struct {
						Reload      string `json:"reload,omitempty"`
						LastUpdated string `json:"last_updated,omitempty"`
					} `json:"parser,omitempty"`
				}{
					Proxies: []config.ProxySource{
						{
							Connections: []string{"invalid-uri"},
						},
					},
				},
			},
			expectError: true,
		},
		{
			name: "ParserConfig with invalid outbound",
			config: &config.ParserConfig{
				ParserConfig: struct {
					Version   int                  `json:"version,omitempty"`
					Proxies   []config.ProxySource `json:"proxies"`
					Outbounds []config.Direction   `json:"outbounds"`
					Parser    struct {
						Reload      string `json:"reload,omitempty"`
						LastUpdated string `json:"last_updated,omitempty"`
					} `json:"parser,omitempty"`
				}{
					Proxies: []config.ProxySource{},
					Outbounds: []config.Direction{
						{
							Tag:  "", // Empty tag should fail
							Type: "selector",
						},
					},
				},
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateParserConfig(tt.config)
			if tt.expectError {
				if err == nil {
					t.Error("Expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
			}
		})
	}
}

// TestValidateURL tests ValidateURL function
func TestValidateURL(t *testing.T) {
	tests := []struct {
		name        string
		url         string
		expectError bool
	}{
		{"Valid HTTPS URL", "https://example.com/subscription", false},
		{"Valid HTTP URL", "http://example.com/subscription", false},
		{"Empty URL", "", true},
		{"URL too long", "https://example.com/" + strings.Repeat("a", subscription.MaxURILength), true},
		{"URL too short", "http://a", true},
		{"URL without scheme", "example.com/subscription", true},
		{"URL without host", "https://", true},
		{"Invalid URL format", "not-a-url", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateURL(tt.url)
			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error for URL %q, got nil", tt.url)
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error for URL %q: %v", tt.url, err)
				}
			}
		})
	}
}

// TestValidateURI tests ValidateURI function
func TestValidateURI(t *testing.T) {
	tests := []struct {
		name        string
		uri         string
		expectError bool
	}{
		{"Valid VLESS URI", "vless://uuid@server:443", false},
		{"Valid VMess URI", "vmess://base64", false},
		{"Valid Trojan URI", "trojan://password@server:443", false},
		{"Empty URI", "", true},
		{"URI too long", "vless://" + strings.Repeat("a", subscription.MaxURILength), true},
		{"URI too short", "vless://", true},
		{"URI without protocol", "uuid@server:443", true},
		{"Invalid URI format", "not-a-uri", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateURI(tt.uri)
			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error for URI %q, got nil", tt.uri)
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error for URI %q: %v", tt.uri, err)
				}
			}
		})
	}
}

// TestValidateURILengthFromRegistry — предел длины прямой ссылки берётся из
// реестра контракта (limits.json max_uri_length = 65536), а не из константы
// конфигуратора (прежние 8192 отвергали длинные awg:// и xhttp-ссылки и с
// ними весь разбор). Отказ несёт код uri_too_long — тот же, что у разбора
// подписки, — и не теряет его сквозь обёртку ValidateParserConfig.
func TestValidateURILengthFromRegistry(t *testing.T) {
	if subscription.MaxURILength != 65536 {
		t.Fatalf("предел реестра %d, ожидался 65536 (limits.json max_uri_length)", subscription.MaxURILength)
	}
	link := func(n int) string {
		const head = "vless://11111111-1111-1111-1111-111111111111@example-1.com:443?x="
		return head + strings.Repeat("a", n-len(head))
	}

	if err := ValidateURI(link(9000)); err != nil {
		t.Errorf("ссылка длиной 9000 отвергнута: %v", err)
	}

	long := link(65537)
	err := ValidateURI(long)
	if err == nil {
		t.Fatal("ссылка длиной 65537 принята")
	}
	if code := linkmap.RejectCode(err); code != subscription.WarnURITooLong {
		t.Errorf("код отказа %q, ожидался %q (%v)", code, subscription.WarnURITooLong, err)
	}
	if !strings.Contains(err.Error(), "65537") || !strings.Contains(err.Error(), "65536") {
		t.Errorf("сообщение не называет длину и предел: %v", err)
	}

	cfg := &config.ParserConfig{}
	cfg.ParserConfig.Proxies = []config.ProxySource{{Connections: []string{long}}}
	if code := linkmap.RejectCode(ValidateParserConfig(cfg)); code != subscription.WarnURITooLong {
		t.Errorf("ValidateParserConfig потерял код отказа: %q", code)
	}
}

// TestValidateOutbound tests ValidateOutbound function
func TestValidateOutbound(t *testing.T) {
	tests := []struct {
		name        string
		outbound    *config.Direction
		expectError bool
	}{
		{
			name: "Valid outbound",
			outbound: &config.Direction{
				Tag:  "proxy-out",
				Type: "selector",
			},
			expectError: false,
		},
		{
			name:        "Nil outbound",
			outbound:    nil,
			expectError: true,
		},
		{
			name: "Empty tag",
			outbound: &config.Direction{
				Tag:  "",
				Type: "selector",
			},
			expectError: true,
		},
		{
			name: "Empty type",
			outbound: &config.Direction{
				Tag:  "proxy-out",
				Type: "",
			},
			expectError: true,
		},
		{
			name: "Tag too long",
			outbound: &config.Direction{
				Tag:  strings.Repeat("a", 257),
				Type: "selector",
			},
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateOutbound(tt.outbound)
			if tt.expectError {
				if err == nil {
					t.Error("Expected error, got nil")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
			}
		})
	}
}
