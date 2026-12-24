package business

// dns_helpers.go — единый дом для парсеров template DNS-секции (dns_options).
//
// SPEC 070 Stage B: раньше эти helper'ы были продублированы между business
// (create_config.go) и presentation (preset_ref_helpers.go) — копия в
// presentation существовала только чтобы не тянуть presentation в business
// (import cycle). presentation уже импортирует business, поэтому достаточно
// одного экспортированного дома здесь; обе стороны зовут отсюда.

import (
	"encoding/json"

	wizardtemplate "singbox-launcher/core/template"
)

// ExtractTemplateDNSTags — выдаёт set tag'ов template-defined DNS-серверов из
// template.DNSOptionsRaw (используется для split'а на overrides vs extras при
// save v6, и для order-aware DNS sync в preview).
func ExtractTemplateDNSTags(td *wizardtemplate.TemplateData) map[string]bool {
	if td == nil || len(td.DNSOptionsRaw) == 0 {
		return nil
	}
	var dnsOpt struct {
		Servers []map[string]interface{} `json:"servers"`
	}
	if err := json.Unmarshal(td.DNSOptionsRaw, &dnsOpt); err != nil {
		return nil
	}
	out := make(map[string]bool, len(dnsOpt.Servers))
	for _, s := range dnsOpt.Servers {
		if tag, ok := s["tag"].(string); ok && tag != "" {
			out[tag] = true
		}
	}
	return out
}
