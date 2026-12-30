package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/mixin"
	"singbox-launcher/internal/debuglog"
)

// settingsPrintForm — версия состава отпечатка. Меняется вместе с составом
// SettingsPrint: прежние записи перестают совпадать, и конфиг собирается заново.
// Меняется и тогда, когда собранное прежней версией нельзя отдавать ядру, пусть
// настройки те же: 2 — v2.5.5, настройки серверов подписки, которые открывают
// компьютер.
const settingsPrintForm = "2:"

// SettingsPrint — отпечаток настроек, из которых собирают конфиг. Записанный
// при сборке, он и после перезапуска говорит, не новее ли настройки конфига.
//
// Считается по разобранному состоянию: форматирование файла и время записи на
// него не влияют. Не входит то, что меняется без правки настроек и в конфиг не
// попадает: итог загрузки подписки и заголовки провайдера, период обновления,
// коды предупреждений узлов, регистрации WARP, комментарий. Не входят и id,
// которые загрузка раздаёт заново, если в файле их нет: у миксина и у узла в
// корне — на них никто не ссылается. "" — посчитать не удалось.
func SettingsPrint(s *State) string {
	if s == nil {
		return ""
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	enc.SetEscapeHTML(false)
	put := func(v interface{}) bool {
		if err := enc.Encode(v); err != nil {
			debuglog.WarnLog("state: settings print: %v", err)
			return false
		}
		return true
	}
	target := struct {
		Target, Platform, Arch string
		LatePresets            []string
		Vars                   []SettingVar
	}{s.Target, s.TargetPlatform, s.TargetArch, append([]string{}, s.LatePresetsSeeded...), append([]SettingVar{}, s.Vars...)}
	mixins := append([]mixin.Mixin{}, s.Mixins...)
	for i := range mixins {
		mixins[i].ID = ""
	}
	if !put(target) || !put(append([]configtypes.Direction{}, s.Directions...)) ||
		!put(append([]Rule{}, s.Rules...)) || !put(s.DNS) || !put(mixins) {
		return ""
	}
	for i := range s.Sources {
		if !put(sourceForPrint(s.Sources[i])) {
			return ""
		}
	}
	return settingsPrintForm + hex.EncodeToString(h.Sum(nil))
}

// BuiltFromOther — конфиг с записью о сборке built собран не из настроек print.
// Пустое — неизвестно, а при сомнении конфиг собирают заново.
func BuiltFromOther(print, built string) bool { return print == "" || print != built }

// sourceForPrint — src уже копия; срез узлов общий с состоянием, поэтому
// правится своя копия.
func sourceForPrint(src Source) Source {
	src.Meta, src.UpdateStatus, src.Update, src.PendingDisabled = nil, nil, nil, nil
	if src.Kind != SourceKindFolder && src.Kind != SourceKindSubscription {
		src.ID = ""
	}
	src.Warnings = nil
	src.Nodes = append([]Node(nil), src.Nodes...)
	for i := range src.Nodes {
		src.Nodes[i].Warnings = nil
	}
	return src
}
