package build

import (
	"encoding/json"
	"testing"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/template"
)

// Слоёный пирог «шаблон → пресет → пользователь» обязан пропускать новые
// поля Направления. Поле, не проведённое через все слои, молча теряется при
// сохранении шаблонной записи — на этом ловились предыдущие правки
// (см. SPEC 104 §11 T2).
func TestUserPatchCarriesDirectionFields(t *testing.T) {
	base := configtypes.Direction{Tag: "vpn-1", Type: "selector"}
	interrupt := true
	form := base
	form.Disabled = true // живёт в записи, в патч не идёт
	form.Auto = &configtypes.DirectionAuto{
		Mode:                      configtypes.AutoModeBalancer,
		Pool:                      3,
		InterruptExistConnections: &interrupt,
	}

	patch := OutboundFieldDiff(form, base)
	if patch == nil {
		t.Fatal("diff пуст: правка двойника не дойдёт до state")
	}
	if _, ok := patch["disabled"]; ok {
		t.Fatalf("выключение попало в патч: %+v", patch)
	}
	if patch["auto"] == nil {
		t.Fatalf("auto не в патче: %+v", patch)
	}

	// Патч живёт в state как map (JSON round-trip) — проверяем именно так.
	raw, err := json.Marshal(patch)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var stored map[string]interface{}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	got := applyOutboundUpdatePatch(base, stored, true)
	if got.Disabled {
		t.Fatalf("патч выключил направление, хотя выключение живёт в записи: %+v", got)
	}
	if got.Auto == nil || got.Auto.Mode != configtypes.AutoModeBalancer || got.Auto.Pool != 3 {
		t.Fatalf("двойник не применился: %+v", got.Auto)
	}
	if got.Auto.InterruptExistConnections == nil || !*got.Auto.InterruptExistConnections {
		t.Fatalf("трёхзначный interrupt потерян: %+v", got.Auto)
	}
}

// Обратный ход: пользователь выключил двойник у направления, которое
// пришло из шаблона с ним. Нулевое значение обязано записаться явно,
// иначе форма не сможет ничего отменить.
func TestUserPatchCanClearTwin(t *testing.T) {
	base := configtypes.Direction{
		Tag:  "vpn-1",
		Auto: &configtypes.DirectionAuto{URL: "http://example.com"},
	}
	form := base
	form.Auto = nil

	patch := OutboundFieldDiff(form, base)
	if patch == nil {
		t.Fatal("очистка должна давать непустой diff")
	}
	if v, ok := patch["auto"]; !ok || v != nil {
		t.Fatalf("снятый двойник должен писаться явным null: %+v", patch)
	}

	raw, _ := json.Marshal(patch)
	var stored map[string]interface{}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got := applyOutboundUpdatePatch(base, stored, true)
	if got.Auto != nil {
		t.Fatalf("двойник не снялся: %+v", got.Auto)
	}
}

// Выключение живёт только в записи: лишний ключ `disabled` у группы пресета
// читается без ошибки и ничего не выключает, переключатель записи действует.
func TestPresetGroupDisabledKeyIgnored(t *testing.T) {
	var preset template.Preset
	if err := json.Unmarshal([]byte(`{"id":"p","outbounds":[{"tag":"g","type":"selector","disabled":true}]}`), &preset); err != nil {
		t.Fatal(err)
	}
	td := &template.TemplateData{Presets: []template.Preset{preset}}
	for _, off := range []bool{false, true} {
		got := MergeOutboundUpdates(configtypes.Direction{Tag: "g", Ref: "p", Disabled: off}, td, template.LocalTarget())
		if got.Type != "selector" || got.Disabled != off {
			t.Errorf("запись выключена=%v: %+v", off, got)
		}
	}
}

// Пресет умеет создать направление с двойником (mode=add, решение D-10) —
// поля должны доехать через JSON-разворачивание.
func TestPresetAddCarriesDirectionFields(t *testing.T) {
	preset := template.Preset{
		ID: "russian",
		Outbounds: []template.PresetOutbound{{
			Mode: "add",
			Tag:  "ru VPN 🇷🇺",
			Type: "selector",
			Auto: &configtypes.DirectionAuto{
				Mode: configtypes.AutoModeFastest,
				URL:  "http://cp.cloudflare.com/generate_204",
			},
		}},
	}
	entries, warns := ExpandPresetOutbounds(&preset, nil, template.LocalTarget())
	if len(warns) > 0 {
		t.Fatalf("неожиданные предупреждения: %+v", warns)
	}
	if len(entries) != 1 {
		t.Fatalf("ожидалась одна запись, got %d", len(entries))
	}
	got := entries[0].Config
	if got.Tag != "ru VPN 🇷🇺" {
		t.Fatalf("тег не доехал: %+v", got)
	}
	if got.Auto == nil || got.Auto.URL == "" {
		t.Fatalf("двойник не доехал: %+v", got.Auto)
	}
}

// Тело referenced-записи живёт в шаблоне/пресете: двойник обязан
// зачищаться вместе с остальным телом, иначе старая настройка навсегда
// перебивала бы обновление шаблона.
func TestStripReferencedBodyClearsTwin(t *testing.T) {
	ob := &configtypes.Direction{
		Tag:  "proxy-out",
		Ref:  configtypes.RefTemplate,
		Auto: &configtypes.DirectionAuto{URL: "http://example.com"},
	}
	stripReferencedBody(ob)
	if ob.Auto != nil {
		t.Fatalf("тело не зачищено: %+v", ob)
	}
	if ob.Tag != "proxy-out" || ob.Ref != configtypes.RefTemplate {
		t.Fatalf("идентичность записи потеряна: %+v", ob)
	}

	// Direct-запись (ref="") не трогаем — её тело и есть источник истины.
	direct := &configtypes.Direction{
		Tag:  "vpn-1",
		Auto: &configtypes.DirectionAuto{URL: "http://example.com"},
	}
	stripReferencedBody(direct)
	if direct.Auto == nil {
		t.Fatalf("direct-запись обеднена: %+v", direct)
	}
}
