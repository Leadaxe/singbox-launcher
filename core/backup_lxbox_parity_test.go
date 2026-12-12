package core

// Паритет бэкапа L×Box → лаунчер (лаунчер #171, #170), боевой шаблон:
//   - пресет локальной сети приезжает как `private-ip` с переменной
//     `outbound` (имена L×Box) и должен лечь включённым правилом
//     `private-ips` с `out` (registry/presets.json read_as, контракт 1.1.204);
//     раньше — выключенное правило «пресет не найден», LAN шёл в прокси;
//   - `cloudflare_udp` с `outbound: vpn-1` должен сохранить канал: у
//     шаблонного сервера теперь объявлены vars, раньше значение отбрасывалось
//     и запрос всегда шёл напрямую.

import (
	"os"
	"path/filepath"
	"testing"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/build"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

func TestBackupImportLxBoxPresetAndDNSParity(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Skipf("боевой шаблон недоступен: %v", err)
	}
	td, err := template.ParseTemplateData(raw)
	if err != nil {
		t.Fatalf("шаблон: %v", err)
	}
	file := []byte(`{
  "lx_backup": 2,
  "exported_by": {"app": "lxbox", "version": "2.26.4", "platform": "android"},
  "exported_at": "2026-12-09T00:00:00Z",
  "directions": [{"tag": "vpn-1", "type": "selector"}],
  "rules": [
    {"kind": "preset", "ref": "private-ip", "enabled": true, "vars": {"outbound": "vpn-1"}}
  ],
  "dns": {"servers": [
    {"kind": "template", "tag": "cloudflare_udp", "enabled": true, "vars": {"outbound": "vpn-1", "dns_ip": "1.0.0.1"}}
  ]}
}`)
	f, _, err := backup.Parse(file)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	st := state.New()
	presets := make([]string, 0, len(td.Presets))
	for _, p := range td.Presets {
		presets = append(presets, p.ID)
	}
	opts := backup.ImportOptions{
		KnownPresets: presets,
		RecordVars:   template.RecordVarDeclsFor(td, nil, build.TargetSpecFromState(st)),
		BlockTag:     td.DirectionBlockTag(),
		SystemTags:   td.SystemOutboundTags(),
	}
	res, err := backup.ImportFile(st, f, opts)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	for _, w := range res.Warnings {
		if w.Code == backup.WarnBackupUnknownPreset {
			t.Errorf("пресет не найден: %+v", w)
		}
	}

	var lan *state.Rule
	for i := range st.Rules {
		if st.Rules[i].Kind == state.RuleKindPreset && st.Rules[i].Ref == "private-ips" {
			lan = &st.Rules[i]
		}
		if st.Rules[i].Ref == "private-ip" {
			t.Errorf("ссылка осталась под id L×Box: %+v", st.Rules[i])
		}
	}
	if lan == nil {
		t.Fatalf("правила private-ips нет после импорта: %+v", st.Rules)
	}
	if !lan.Enabled {
		t.Errorf("private-ips выключено после импорта")
	}
	if lan.Vars["outbound"] != "vpn-1" || lan.Vars["out"] != "" {
		t.Errorf("vars private-ips: %v, ожидалось outbound=vpn-1", lan.Vars)
	}

	var cf *state.DNSServer
	for i := range st.DNS.Servers {
		if st.DNS.Servers[i].Tag == "cloudflare_udp" {
			cf = &st.DNS.Servers[i]
		}
	}
	if cf == nil {
		t.Fatalf("cloudflare_udp нет после импорта: %+v", st.DNS.Servers)
	}
	if !cf.Enabled || cf.Vars["outbound"] != "vpn-1" || cf.Vars["dns_ip"] != "1.0.0.1" {
		t.Errorf("cloudflare_udp после импорта: enabled=%v vars=%v, ожидалось outbound=vpn-1 dns_ip=1.0.0.1", cf.Enabled, cf.Vars)
	}
}
