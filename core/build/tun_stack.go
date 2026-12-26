package build

import (
	"strings"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/template"
)

// Стек TUN (переменная tun_stack) на двух линиях ядра (SPEC 215).
//
// Ядро 1.15 собрано без gVisor: `gvisor` и `mixed` оно молча заменяет своим
// стеком, его имя — `go`. Ядро 1.14 значения `go` не знает и с ним не
// стартует. Ядро у каждой цели своё, поэтому в состоянии и в бэкапе живёт имя,
// которое принимают обе линии (TunStackOwn), а `go` появляется только на
// экране и в конфиге цели с ядром 1.15+.
const (
	TunStackVar    = "tun_stack"
	TunStackSystem = "system"
	// TunStackOwn — хранимое имя собственного стека ядра.
	TunStackOwn = "gvisor"
	// TunStackGo — имя того же стека в ядре 1.15+.
	TunStackGo = "go"

	tunStackGoMinCore = nodeflow.TunStackGoMinCore
)

// TunStackIsGo — ядро цели знает стек go. Неизвестная версия — нет: имя
// `gvisor` принимают обе линии.
func TunStackIsGo(target template.TargetSpec) bool {
	if CoreVersionForTarget == nil {
		return false
	}
	version := strings.TrimSpace(CoreVersionForTarget(target))
	return version != "" && nodeflow.CoreAtLeast(version, tunStackGoMinCore)
}

// TunStackStored — хранимое имя для ядра 1.15+: там `gvisor`, `mixed` и `go` —
// один и тот же стек, он же умолчание (stored == "").
func TunStackStored(stored string) string {
	if strings.TrimSpace(stored) == TunStackSystem {
		return TunStackSystem
	}
	return TunStackOwn
}

// TunStackGoOptions — выбор стека у цели с ядром 1.15+: хранимые значения и их
// подписи.
func TunStackGoOptions() (values, titles []string) {
	return []string{TunStackOwn, TunStackSystem}, []string{TunStackGo, TunStackSystem}
}

// VarsForConfig — сохранённые значения переменных такими, какими их берёт
// сборка: стек под ядро цели, негодный размер кэша DNS снят. Карту вызывающего
// не меняет.
func VarsForConfig(td *template.TemplateData, vars map[string]string, target template.TargetSpec) map[string]string {
	return tunStackVarsForCore(td, sanitizeDNSCacheVars(vars, nil), target)
}

// tunStackVarsForCore — переменные сборки со стеком под ядро цели. Карта
// состояния не правится: при отличии возвращается копия.
func tunStackVarsForCore(td *template.TemplateData, vars map[string]string, target template.TargetSpec) map[string]string {
	declared := false
	for i := range td.Vars {
		if td.Vars[i].Name == TunStackVar {
			declared = true
			break
		}
	}
	if !declared {
		return vars
	}
	stored, has := vars[TunStackVar]
	value := stored
	switch {
	case TunStackIsGo(target):
		if value = TunStackStored(stored); value == TunStackOwn {
			value = TunStackGo
		}
	case stored == TunStackGo:
		// `go` мог приехать из чужого файла — старому ядру его не отдаём.
		value = TunStackOwn
	}
	if has && value == stored || !has && value == "" {
		return vars
	}
	out := make(map[string]string, len(vars)+1)
	for k, v := range vars {
		out[k] = v
	}
	out[TunStackVar] = value
	return out
}
