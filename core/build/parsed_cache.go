package build

import (
	"encoding/json"
	"strings"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/internal/debuglog"
)

// ParsedCache — in-memory результат парсинга подписок: готовые к вставке
// JSON-блоки sing-box outbound + WireGuard endpoint объекты.
//
// SPEC 052 phase 8: формат `bin/outbounds.cache.json` удалён;
// `core/outboundscache` package retired. Эта структура — pure-data carrier
// между Update/Rebuild (в `core/`) и BuildConfig (в `core/build/`).
//
// Заполняет его NewParsedCache из результата эмиссии: у сборки этого компьютера
// — core.buildSnapshotFromState, у Конфигуратора — business.inMemoryCacheFromModel.
type ParsedCache struct {
	// Outbounds — готовые JSON-блоки sing-box outbound (первыми в секции outbounds).
	Outbounds []json.RawMessage

	// Endpoints — WireGuard endpoints (если используются).
	Endpoints []json.RawMessage

	// Warnings — non-fatal замечания парсера, о которых должен узнать
	// пользователь (например, деградированные naive-ноды на ядре без
	// with_naive_outbound). Caller (RebuildConfigIfDirty) присоединяет их
	// к Result.Validation.Warnings; BuildConfig это поле не читает.
	Warnings []string

	// NodeOrigins — финальный тег узла → источник, из которого он приехал
	// (SPEC 113-B). Граф-санитайзер видит только теги; выбросив узел за
	// висячий detour, он обязан назвать источник, у которого сломался
	// переход, — иначе исключение снова становится молчаливым. Пустая карта
	// не ошибка: узел тогда назовут собственным тегом.
	NodeOrigins map[string]NodeOrigin

	// RecordFlags — финальный тег узла → поля его записи
	// (skip_tailscale_presets, allow_*; D-134): пресеты с for_each_node*
	// читают их как @node.<поле>. Только узлы с поднятым флагом; у узла
	// подписки записи нет — его тега здесь не бывает.
	RecordFlags map[string]configtypes.NodeRecordFlags
}

// NewParsedCache переводит результат эмиссии (OutboundGenerationResult) в кэш
// сборки. Блок эмиссии — "\t// <подпись>\n\t{…},": отступ и хвостовая запятая
// снимаются всегда.
//
// labels — оставить подпись узла комментарием: её показывают вкладка Final и
// config.json машины. config.json этого компьютера пишется без комментариев.
func NewParsedCache(outbounds, endpoints []string, origins map[string]NodeOrigin, flags map[string]configtypes.NodeRecordFlags, labels bool) *ParsedCache {
	return &ParsedCache{
		Outbounds:   rawNodeBlocks(outbounds, labels),
		Endpoints:   rawNodeBlocks(endpoints, labels),
		NodeOrigins: origins,
		RecordFlags: flags,
	}
}

func rawNodeBlocks(in []string, labels bool) []json.RawMessage {
	if len(in) == 0 {
		return nil
	}
	out := make([]json.RawMessage, 0, len(in))
	for _, s := range in {
		block := strings.TrimSpace(strings.TrimRight(s, ",\n\r\t "))
		if !labels {
			block = strings.TrimSpace(string(jsonc.ToJSON([]byte(block))))
		}
		if block == "" {
			continue
		}
		if !labels && !json.Valid([]byte(block)) {
			debuglog.WarnLog("build: skipping an invalid node block: %.80q", block)
			continue
		}
		out = append(out, json.RawMessage(block))
	}
	return out
}

// NodeOrigin — чей это узел: ULID источника и его человеческая подпись.
// Зеркалит config.NodeOrigin; своё определение здесь, потому что core/build
// про core/config не знает (и не должен: зависимость идёт в другую сторону).
type NodeOrigin struct {
	SourceID    string
	SourceLabel string
	// Container — узел подписки или папки (не корневой): цель правила на
	// него — перехват тега (SPEC 205, TargetNotRoot).
	Container bool
	// RuleTarget — сервер папки, годный в цель правила и detour DNS-сервера
	// (SPEC 205 §13): под запретом контейнера он не стоит.
	RuleTarget bool
}

// SourceExclusion — источник, чьи узлы выброшены на последнем рубеже
// кольцом зависимостей через detour (SPEC 113-B). Та же тройка, что у config.SourceExclusion, плюс счётчик;
// вызывающий доливает эти записи в отчёт сборки поверх записей парсера.
//
// DroppedNodes (SPEC 115) — СКОЛЬКО узлов источника снято. Санитайзер работает
// по узлам, а отчёт группируется по источнику: у подписки на 500 узлов один
// сломанный переход снимает их все разом, и без числа пометка «источник
// пострадал» не отличает потерю одного узла от потери всей подписки.
type SourceExclusion struct {
	SourceID     string
	SourceLabel  string
	Reason       string
	DroppedNodes int
}

// GraphWarning — запись последнего рубежа с кодом реестра (правило 7
// граф-санитайзера, SPEC 189): адресат — источник элемента, текст UI берёт из
// реестра по Code, Reason — запасная строка.
type GraphWarning struct {
	SourceID    string
	SourceLabel string
	Subject     string
	Code        string
	Params      map[string]string
	Reason      string
}

// DetourStripped — узлы одного источника, у которых последний рубеж снял
// detour на недоступную цель (контракт 1.1.171, detour_unavailable): цели нет
// в собранном конфиге — например, исчез селектор шаблона. Узлы остаются и
// ходят напрямую; вызывающий кладёт запись в отчёт сборки с кодом.
type DetourStripped struct {
	SourceID    string
	SourceLabel string
	// Target — тег цели detour, как он стоял в узле.
	Target string
	// Nodes — теги узлов, потерявших хоп, в порядке записей.
	Nodes []string
}
