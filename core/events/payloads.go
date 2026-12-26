package events

// Payload-структуры — конкретные типы для Event.Payload по Kind.
//
// При получении события подписчик приводит Payload к ожидаемому типу:
//
//	bus.Subscribe(events.StateChanged, func(ev events.Event) {
//	    p, ok := ev.Payload.(events.StateChangedPayload)
//	    if !ok { return } // защита от Publish с некорректным payload'ом
//	    // ... использовать p.Changed
//	})
//
// При добавлении новой константы EventKind — добавить здесь соответствующий *Payload.

// StateChangedPayload сопровождает Kind StateChanged.
type StateChangedPayload struct {
	// Changed — список «доменов» состояния, которые поменялись
	// ("proxies", "tun", "dns", "rules", "vars", ...).
	Changed []string
	// Source — кто записал состояние. "" — собственное сохранение
	// приложения (Конфигуратор, маркеры StateService);
	// StateSourceDebugAPI — запись через debug API (SPEC 160 §E).
	Source string
	// Target — чьё состояние записано: constants.ConfigTargetLocal или
	// constants.ConfigTargetRemote. "" у публикаций без Source.
	Target string
	// MachineID — id удалённой машины при Target == ConfigTargetRemote,
	// иначе "".
	MachineID string
	// Replaced — файл заменён целиком: его записи не продолжение тех, что
	// открыты в окне.
	Replaced bool
}

// StateSourceDebugAPI — значение StateChangedPayload.Source для записей
// состояния через debug API. Окно Конфигуратора по нему узнаёт внешнюю
// правку и предлагает перечитать состояние.
const StateSourceDebugAPI = "debugapi"

// StateSourceAutoUpdate — значение StateChangedPayload.Source, когда файл
// состояния машины переписал обход авто-деплоя (SPEC 164 §4.2). Вопроса в
// Конфигураторе не вызывает: свежие узлы его Save переносит сам
// (state.SaveOver).
const StateSourceAutoUpdate = "auto-update"

// StateSourceNodeFix — значение StateChangedPayload.Source, когда узел
// поправила кнопка решения ошибки сертификата (SPEC 196 §4): открытый
// Конфигуратор той же цели предлагает перечитать состояние.
const StateSourceNodeFix = "node-fix"

// ConfigBuiltPayload сопровождает Kind ConfigBuilt.
type ConfigBuiltPayload struct {
	// OK — true, если build + sing-box check прошли, файл записан.
	OK bool
	// Error — заполнено при OK == false.
	Error error
	// Warnings — non-fatal предупреждения от build/validate.
	Warnings []string
	// DisabledNodes — узлы, выключенные страховкой «ядро отвергло узел»
	// (SPEC 132) в ЭТОМ проходе сборки. Пусто в подавляющем большинстве
	// сборок: успешная проверка не выключает ничего.
	//
	// Едет и при OK:false: цикл мог выключить несколько узлов и упереться в
	// ошибку не про узел — выключенные при этом остаются выключенными, и
	// человек обязан узнать об этом обоими путями.
	DisabledNodes []DisabledNode
}

// DisabledNode — одна строка списка «выключено ядром» (SPEC 132 §6.1).
type DisabledNode struct {
	// SourceLabel — подпись источника ("" — не определён).
	SourceLabel string
	// Tag — финальный тег, которым узел назвало ядро.
	Tag string
	// Reason — дословный текст ядра.
	Reason string
}

// VpnStateChangedPayload сопровождает Kind VpnStateChanged.
type VpnStateChangedPayload struct {
	Running bool
}

// MachineAutoDeployPayload сопровождает Kind MachineAutoDeploy (SPEC 164).
type MachineAutoDeployPayload struct {
	// ID / Name — машина из реестра.
	ID   string
	Name string
	// Result — services.AutoDeployApplied | AutoDeployFailed |
	// AutoDeployBuildFailed | AutoDeployUnreachable (skipped не публикуется).
	Result string
	// SHA — sha256 отправленного конфига при applied.
	SHA string
	// Note — одна строка причины, не локализована: переводит показ.
	Note string
	// Code — services.AutoDeployCode…; пусто — причина только в Note.
	Code string
}

// StateSourceSavedState — значение StateChangedPayload.Source, когда текущим
// сделали другое сохранённое состояние (список Saved states вкладки Local).
const StateSourceSavedState = "saved-state"

// StateSourceProfileCopy — значение StateChangedPayload.Source, когда настройки
// машины заменили копией с другой машины (окно Edit).
const StateSourceProfileCopy = "profile-copy"

// StateSourceSnapshot — значение StateChangedPayload.Source, когда настройки
// вернули к снимку (settings_snapshots.go).
const StateSourceSnapshot = "snapshot"

// StateSourceAppSetting — значение StateChangedPayload.Source, когда настройку
// профиля записало другое окно приложения: уровень лога, Save choice у
// Tailscale, «Switch to proxy mode», «Start without IPv6».
const StateSourceAppSetting = "app-setting"
