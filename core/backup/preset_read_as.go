package backup

// Правило чтения пары пресетов с разными id у двух сторон (контракт 1.1.204,
// registry/presets.json, поле read_as): лаунчер #171 — у L×Box пресет
// локальной сети зовётся `private-ip` с переменной `outbound`, у лаунчера —
// `private-ips` с `out`. Без правила ссылка из бэкапа L×Box приезжала
// выключенной («пресет не найден»), и трафик в локальную сеть уходил в прокси.
//
// Таблица — из реестра, не из кода: имён пресетов здесь нет.

import (
	"encoding/json"
	"sync"

	"singbox-launcher/contract"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
)

// presetReadAs — запись read_as реестра: под каким id и с какими именами
// переменных читать ссылку на пресет, если своего id у читателя нет.
type presetReadAs struct {
	Ref  string            `json:"ref"`
	Vars map[string]string `json:"vars"`
}

var (
	presetReadAsOnce  sync.Once
	presetReadAsTable map[string]presetReadAs
)

// presetReadAsRules — id пресета в файле → правило чтения; один раз из
// вшитого реестра.
func presetReadAsRules() map[string]presetReadAs {
	presetReadAsOnce.Do(func() {
		presetReadAsTable = map[string]presetReadAs{}
		raw, err := contract.Registry.ReadFile("registry/presets.json")
		if err != nil {
			debuglog.WarnLog("backup: presets registry: %v", err)
			return
		}
		var reg struct {
			Presets map[string]struct {
				ReadAs *presetReadAs `json:"read_as"`
			} `json:"presets"`
		}
		if err := json.Unmarshal(raw, &reg); err != nil {
			debuglog.WarnLog("backup: presets registry: %v", err)
			return
		}
		for id, p := range reg.Presets {
			if p.ReadAs != nil && p.ReadAs.Ref != "" {
				presetReadAsTable[id] = *p.ReadAs
			}
		}
	})
	return presetReadAsTable
}

// applyPresetReadAs переводит ссылку на пресет чужой стороны в свою: только
// когда id из файла у читателя нет, а id из read_as есть. Переменные
// переименовываются по той же записи; своё имя, уже заданное в файле, не
// перетирается.
func applyPresetReadAs(r *state.Rule, presets tagSet) {
	if r.Kind != state.RuleKindPreset || presets.empty() || presets.has(r.Ref) {
		return
	}
	ra, ok := presetReadAsRules()[r.Ref]
	if !ok || !presets.has(ra.Ref) {
		return
	}
	r.Ref = ra.Ref
	if len(r.Vars) == 0 || len(ra.Vars) == 0 {
		return
	}
	vars := make(map[string]string, len(r.Vars))
	for k, v := range r.Vars {
		vars[k] = v
	}
	for from, to := range ra.Vars {
		v, ok := vars[from]
		if !ok {
			continue
		}
		delete(vars, from)
		if _, taken := vars[to]; !taken {
			vars[to] = v
		}
	}
	r.Vars = vars
}
