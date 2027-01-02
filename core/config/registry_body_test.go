package config

// Линтер секций body реестра контракта (SPEC 131, волна W1).
//
// Секция body описывает ТЕЛО узла sing-box: порядок полей структур ядра,
// типы, enum'ы, конфликты и коды деградации. Из неё в волне W2 работают
// санитайзер и эмиттер обеих сторон, поэтому реестр обязан быть
// самосогласованным: неописанное поле молча уедет в ядро (и уронит весь
// config.json), а код без записи в warnings.json UI нарисовать не сможет.
//
// Что проверяется:
//   - order покрывает ровно fields (и наоборот) на всех уровнях вложенности;
//   - каждый ref указывает на существующую суб-схему;
//   - каждый code объявлен в registry/warnings.json (в том числе код
//     деградации on_invalid — иначе снятие поля осталось бы молчаливым);
//   - on_invalid.action из словаря §3.2, value только у coerce и только из
//     values enum'а: подстановка вне набора уронила бы весь конфиг;
//   - normalize из словаря §4;
//   - type из словаря SPEC §4, у enum есть values, у ref есть ref;
//   - каждое поле из SPECS/131-.../core_schema.draft.json отражено в реестре
//     либо помечено skip с причиной.
//
// Go 1.20-совместимо: Win7-джоба собирает весь модуль тулчейном go1.20 —
// ни slices, ни maps, ни min/max (память win7-build-go120).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const (
	registryBodyDir = "../../contract/registry"
	coreSchemaDraft = "../../SPECS/131-F-C-UNIFIED_NODE_PIPELINE/core_schema.draft.json"
)

// registryFieldTypes — словарь типов поля из SPEC 131 §4.
var registryFieldTypes = map[string]bool{
	"string":          true,
	"int":             true,
	"uint16":          true,
	"bool":            true,
	"duration":        true,
	"listable_string": true,
	"string_array":    true,
	"object":          true,
	"enum":            true,
	"ref":             true,
	"array":           true,
	// SPEC 131 W2c: два типа сверх словаря §4, оба — форма ЯДРА, а не
	// выдумка кода.
	//
	// awg_range — AWGRange форка (option/wireguard_awg.go): число ИЛИ строка
	// "min-max", ядро принимает обе формы (проверено `sing-box check` на
	// 1.14.1-lx.4). Пока эти поля стояли как "string", санитайзер снимал у
	// них числовую форму — то есть ровно ту, которой их пишут парсеры, — и
	// AWG-узел терял всю обфускацию h1..h4 молча.
	//
	// int_array — []uint8 из трёх байт (peers[].reserved, Cloudflare WARP);
	// string_array ронял поле целиком.
	"awg_range": true,
	"int_array": true,
}

// registryNormalizeModes — допустимые значения normalize.
//
// Флаг ставится ТОЛЬКО там, где ядро регистрозависимо И обе стороны
// нормализуют (SPEC 131 §4): без него регистр не трогается. Пример цены
// ошибки — xhttp x_padding_placement принимает лишь camelCase
// "queryInHeader", и нормализация к lowercase ломает рабочий узел
// (DRIFT §9.2).
// range_order — своп перевёрнутой пары границ у типа awg_range («40-10» →
// «10-40»), МОЛЧА: порядок границ смысла не несёт (ядро выбирает значение ИЗ
// диапазона), а замена без смены смысла кода не даёт — то же правило, что у
// trim. У таймингов AWG 3.x флаг не ставится: там перевёрнутая пара —
// опечатка человека, и он обязан её увидеть (контракт 1.1.11).
var registryNormalizeModes = map[string]bool{
	"trim": true, "lower": true, "trim_lower": true, "hex_only": true,
	"range_order": true,
	// Перенесены из маппера (SPEC 133 §6.0): правят ЗНАЧЕНИЕ, а значит
	// принадлежат телу и обязаны действовать на всех входах, не только на
	// ссылке.
	"cidr_prefix": true, "base64_std": true, "duration_bare_seconds": true,
	// base64_rawurl — зеркало base64_std для ядра, которое декодирует ключ
	// только RawURL (tls.reality.public_key).
	"base64_rawurl": true,
	// cidr_masked — префикс СЕТИ: голый адрес + обнуление битов хоста
	// (контракт 1.1.63, tailscale advertise_routes).
	"cidr_masked": true,
}

// registryItemInvalidActions — допустимые действия реакции на негодный
// ЭЛЕМЕНТ списка. Исход один: элемент выбрасывается, остальные остаются;
// снять поле целиком умеет `pattern`.
var registryItemInvalidActions = map[string]bool{"": true, "drop_item": true}

// registryItemPatternTypes — типы полей, у которых элемент вообще есть.
//
// `item_pattern` у скалярного поля не сработал бы ни разу и читался бы как
// рабочее правило — ровно тот класс дефекта, от которого стоит линтер.
var registryItemPatternTypes = map[string]bool{
	"listable_string": true, "string_array": true,
}

// registryMinWhenActions — допустимые действия условного минимума.
var registryMinWhenActions = map[string]bool{"drop": true, "drop_node": true}

// registryRelationKinds — виды связей МЕЖДУ НЕСКОЛЬКИМИ полями (body.relations).
//
// Вид, которого нет в словаре, санитайзер пропускает МОЛЧА (реестр вправе
// уехать вперёд кода), то есть опечатка в `kind` тихо отключила бы правило —
// ловим её здесь, как и опечатку в `pattern`.
var registryRelationKinds = map[string]bool{"ranges_disjoint": true, "cooccurrence": true, "ordered": true}

// registryRelationWhenOps — служебные операторы условия связи (`$…`).
//
// Оператора, которого нет в словаре, санитайзер считает НЕвыполненным, и
// правило молча не срабатывает — опечатку ловим здесь.
var registryRelationWhenOps = map[string]bool{"$range_width": true}

// registryRelationActions — что связь делает с узлом.
//
// `drop` (снять участвующие поля) — только у `ordered` (контракт 1.1.63): у
// остальных видов исполнитель его не знает и связь молча стала бы `warn`.
var registryRelationActions = map[string]bool{"warn": true, "drop_node": true, "drop": true}

// registryOnInvalidActions — допустимые действия on_invalid.
var registryOnInvalidActions = map[string]bool{
	"drop": true, "coerce": true, "drop_node": true, "unwrap": true,
}

// registryNodeSources — словарь ВХОДОВ узла (секция `sources` схем реестра).
//
// Его читают правила значений, различающие, КТО сочинил значение: тело в
// форме ядра (`singbox`) человек или подписка написали сами, остальное собрал
// маппер из ссылки, .conf или профиля.
var registryNodeSources = map[string]bool{
	"uri": true, "singbox": true, "xray": true, "wgconf": true, "amnezia": true, "ovpn": true,
}

// checkBodyCondition — линтер условия применимости правила значения.
//
// Условие без путей молча «выполнено всегда», то есть правило перестаёт быть
// условным и тихо расползается на узлы, которым не адресовано. Пустой список
// здесь опаснее отсутствия условия: отсутствие видно, пустота — нет.
func checkBodyCondition(t *testing.T, where string, c *bodyCondition) {
	t.Helper()
	if c == nil {
		return
	}
	// Предикаты путей: скаляр либо ровно один из операторов in / not_in с
	// непустым списком. Незнакомый оператор санитайзер считает ложным, и
	// правило молча перестало бы работать — ловим здесь.
	for path, want := range c.Values {
		if strings.TrimSpace(path) == "" {
			t.Errorf("%s: when содержит пустой путь-предикат", where)
			continue
		}
		op, isOp := want.(map[string]interface{})
		if !isOp {
			continue
		}
		list, ok := op["in"].([]interface{})
		if !ok {
			list, ok = op["not_in"].([]interface{})
		}
		if !ok || len(list) == 0 || len(op) != 1 {
			t.Errorf("%s: предикат %s — допустим только один оператор in / not_in с непустым списком", where, path)
		}
	}
	if len(c.AnySet) == 0 {
		if len(c.Values) > 0 || len(c.SourceKind) > 0 {
			return
		}
		t.Errorf("%s: when без any_set и без предикатов путей — условие выполнено всегда, правило перестаёт быть условным", where)
		return
	}
	seen := make(map[string]bool, len(c.AnySet))
	for _, p := range c.AnySet {
		if strings.TrimSpace(p) == "" {
			t.Errorf("%s: when.any_set содержит пустой путь", where)
			continue
		}
		if seen[p] {
			t.Errorf("%s: when.any_set повторяет путь %q", where, p)
		}
		seen[p] = true
	}
}

// registryPendingCodes — коды, которых в warnings.json ещё нет: они
// объявлены в SPECS/131-F-C-UNIFIED_NODE_PIPELINE/new_codes.md и доедут
// вместе с правкой реестра кодов (её ведёт отдельный агент).
//
// Список обязан пустеть: код, задержавшийся здесь, UI нарисовать не сможет.
var registryPendingCodes = map[string]bool{
	// SPEC 131 W1: ждёт warnings.json
}

// registryFieldFormats — допустимые значения format.
var registryFieldFormats = map[string]bool{
	"uuid": true, "hex": true, "base64": true, "host": true,
	"port": true, "ipv4": true, "cidr": true,
	// SPEC 131 W2d: ключ Curve25519/X25519 — 32 байта ПОСЛЕ декода. Одного
	// «декодируется» мало: `enabled` и `true` — валидный base64, и на них
	// ядро отвечает «invalid public_key» отказом всего конфига.
	"base64_32": true,
	// SPEC 131 W2c: путь, который ядро разбирает через url.Parse
	// (ws/httpupgrade/http). Битое percent-кодирование там = «invalid URL
	// escape» и отказ ВСЕГО конфига, а не одного узла.
	"url_path": true,
}

// bodyField — поле схемы тела. Разбирается лениво: вложенность описывается
// теми же структурами, а неизвестные атрибуты ловит проверка по схеме.
type bodyField struct {
	Type           string                `json:"type"`
	Ref            string                `json:"ref"`
	Inline         bool                  `json:"inline"`
	Items          *bodyField            `json:"items"`
	Order          []string              `json:"order"`
	Fields         map[string]*bodyField `json:"fields"`
	Values         []interface{}         `json:"values"`
	Format         string                `json:"format"`
	Pattern        string                `json:"pattern"`
	ItemPattern    string                `json:"item_pattern"`
	OnItemInvalid  *bodyOnItemInvalid    `json:"on_item_invalid"`
	ItemForbidden  *bodyItemForbidden    `json:"item_forbidden"`
	AbsentValues   []interface{}         `json:"absent_values"`
	Code           string                `json:"code"`
	ForbiddenFor   []string              `json:"forbidden_for"`
	ForbiddenCodes map[string]string     `json:"forbidden_codes"`
	AllowedFor     []string              `json:"allowed_for"`
	Conflicts      []bodyRelation        `json:"conflicts"`
	Requires       []bodyRelation        `json:"requires"`
	OnInvalid      *bodyOnInvalid        `json:"on_invalid"`
	Advisory       []bodyAdvisory        `json:"advisory"`
	Normalize      string                `json:"normalize"`
	NormalizeCode  string                `json:"normalize_code"`
	DefaultWhen    *bodyDefaultWhen      `json:"default_when"`
	MaxWhen        *bodyMaxWhen          `json:"max_when"`
	MinWhen        *bodyMinWhen          `json:"min_when"`
	CoerceWhen     *bodyCoerceWhen       `json:"coerce_when"`
	OnHopRequired  *bodyOnHopRequired    `json:"on_hop_required"`
	Skip           string                `json:"skip"`
	Role           string                `json:"role"`
	BuildTag       string                `json:"build_tag"`
	MinCore        string                `json:"min_core"`
	OnCoreUnsup    *bodyOnCoreUnsup      `json:"on_core_unsupported"`
	RangeForm      *bodyRangeForm        `json:"range_form"`
	Level          string                `json:"level"`
	LevelMark      string                `json:"level_mark"`
	Form           *bodyFieldForm        `json:"form"`
	DescEn         string                `json:"desc_en"`
	DescRu         string                `json:"desc_ru"`
}

// bodyFieldForm — атрибут `form` поля (контракт 1.1.122).
type bodyFieldForm struct {
	Block          string         `json:"block"`
	VisibleWhen    *bodyCondition `json:"visible_when"`
	Required       bool           `json:"required"`
	RequiredUnless *struct {
		Set    []string `json:"set"`
		Absent []string `json:"absent"`
	} `json:"required_unless"`
	Min *float64 `json:"min"`
	Max *float64 `json:"max"`
	// Контракт 1.1.123: только у ref-поля общей секции.
	ExcludeVariants []string `json:"exclude_variants"`
	ExcludeFields   []string `json:"exclude_fields"`
	// Контракт 1.1.123: пути, которые форма пишет вместе с полем.
	Implies map[string]interface{} `json:"implies"`
}

// bodyFormSection — секция `form` тела протокола (контракт 1.1.122;
// fixed — 1.1.123).
type bodyFormSection struct {
	Blocks  []string               `json:"blocks"`
	Fixed   map[string]interface{} `json:"fixed"`
	Choices []struct {
		ID      string `json:"id"`
		Block   string `json:"block"`
		Options []struct {
			ID    string                 `json:"id"`
			Paths []string               `json:"paths"`
			Set   map[string]interface{} `json:"set"`
		} `json:"options"`
	} `json:"choices"`
}

// bodyDefaultWhen — дефолт, который реестр велит МАТЕРИАЛИЗОВАТЬ явно
// (SPEC 131 §3.2): обычные `default` в тело не пишутся.
type bodyDefaultWhen struct {
	Absent bool           `json:"absent"`
	Value  interface{}    `json:"value"`
	Code   string         `json:"code"`
	When   *bodyCondition `json:"when"`
}

// bodyMaxWhen — условный потолок значения (контракт 1.1.5).
type bodyMaxWhen struct {
	Max           *float64       `json:"max"`
	Code          string         `json:"code"`
	When          *bodyCondition `json:"when"`
	Keep          bool           `json:"keep"`
	ExceptSources []string       `json:"except_sources"`
	NoteCode      string         `json:"note_code"`
}

// bodyMinWhen — условный минимум значения (контракт 1.1.11).
type bodyMinWhen struct {
	Min          *float64       `json:"min"`
	Code         string         `json:"code"`
	Action       string         `json:"action"`
	AbsentIsZero bool           `json:"absent_is_zero"`
	When         *bodyCondition `json:"when"`
}

// bodyRelation2 — связь между НЕСКОЛЬКИМИ полями тела (body.relations).
type bodyRelation2 struct {
	Kind     string    `json:"kind"`
	Paths    []string  `json:"paths"`
	Defaults []float64 `json:"defaults"`
	Action   string    `json:"action"`
	Code     string    `json:"code"`
	DescEn   string    `json:"desc_en"`
	DescRu   string    `json:"desc_ru"`
	// When — условие срабатывания связи; у `cooccurrence` обязательно.
	When map[string]interface{} `json:"when"`
}

// bodyCondition — условие применимости правила значения.
//
// Кроме `any_set`/`source_kind` условие несёт предикаты по значению путей
// (контракт 1.1.56): ключ — путь тела, значение — скаляр либо оператор
// `{"in": […]}` / `{"not_in": […]}`, грамматика `when` маппера.
type bodyCondition struct {
	AnySet     []string
	SourceKind []string
	Values     map[string]interface{}
}

func (c *bodyCondition) UnmarshalJSON(data []byte) error {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*c = bodyCondition{}
	for key, val := range raw {
		switch key {
		case "any_set":
			if err := json.Unmarshal(val, &c.AnySet); err != nil {
				return err
			}
		case "source_kind":
			if err := json.Unmarshal(val, &c.SourceKind); err != nil {
				return err
			}
		default:
			var v interface{}
			if err := json.Unmarshal(val, &v); err != nil {
				return err
			}
			if c.Values == nil {
				c.Values = map[string]interface{}{}
			}
			c.Values[key] = v
		}
	}
	return nil
}

// bodyOnInvalid — правило SPEC 131 §3.2: что делать со значением, не
// прошедшим ограничение поля.
type bodyOnInvalid struct {
	Action   string      `json:"action"`
	Value    interface{} `json:"value"`
	Code     string      `json:"code"`
	Key      string      `json:"key"`
	ElseCode string      `json:"else_code"`
}

// bodyItemForbidden — запрещённые значения элемента списка (контракт 1.1.63).
type bodyItemForbidden struct {
	Values []interface{} `json:"values"`
	Code   string        `json:"code"`
}

// bodyOnItemInvalid — реакция на негодный ЭЛЕМЕНТ списка (`item_pattern`).
type bodyOnItemInvalid struct {
	Action string `json:"action"`
	Code   string `json:"code"`
}

// bodyAdvisory — значения enum, которые ядро принимает, но узел получает
// информационный код (ss legacy-шифры → ss_method_legacy, D-122;
// отпечаток без гибридного шара под REALITY → reality_fp_not_chrome, D-119).
type bodyAdvisory struct {
	Values []interface{} `json:"values"`
	Except []interface{} `json:"except"`
	When   *bodyRelation `json:"when"`
	Code   string        `json:"code"`
}

type bodyRelation struct {
	With   string      `json:"with"`
	Path   string      `json:"path"`
	Equals interface{} `json:"equals"`
	Set    interface{} `json:"set"`
	Code   string      `json:"code"`
}

// bodyCoerceWhen — условная замена годного значения (контракт 1.1.61).
type bodyCoerceWhen struct {
	Values []interface{}  `json:"values"`
	Value  interface{}    `json:"value"`
	Code   string         `json:"code"`
	When   *bodyCondition `json:"when"`
}

// bodyOnHopRequired — действие ключа каталога strip цепочки (контракт 1.1.61).
type bodyOnHopRequired struct {
	Action string `json:"action"`
	Code   string `json:"code"`
}

// bodySection — секция body (или common) одного файла реестра.
// bodyOnCoreUnsup — `on_core_unsupported` (контракт 1.1.60).
type bodyOnCoreUnsup struct {
	Action string `json:"action"`
	Code   string `json:"code"`
}

// bodyRangeForm — `range_form` поля awg_range (контракт 1.1.60).
type bodyRangeForm struct {
	MinCore     string           `json:"min_core"`
	BuildTag    string           `json:"build_tag"`
	Level       string           `json:"level"`
	OnCoreUnsup *bodyOnCoreUnsup `json:"on_core_unsupported"`
}

type bodySection struct {
	MinCore     string                `json:"min_core"`
	BuildTag    string                `json:"build_tag"`
	OnCoreUnsup *bodyOnCoreUnsup      `json:"on_core_unsupported"`
	Levels      []string              `json:"levels"`
	ExitCapable *bodyCondition        `json:"exit_capable_when"`
	Core        string                `json:"core"`
	Order       []string              `json:"order"`
	Fields      map[string]*bodyField `json:"fields"`
	Skipped     map[string]string     `json:"skipped"`
	Relations   []bodyRelation2       `json:"relations"`
	Form        *bodyFormSection      `json:"form"`
	// FieldsUnchecked — снятый атрибут (контракт 1.1.122): его эквивалент —
	// wildcard `order: ["*"]`. Читается только затем, чтобы запретить.
	FieldsUnchecked *bool `json:"fields_unchecked"`
	Variants        map[string]*struct {
		Order  []string              `json:"order"`
		Fields map[string]*bodyField `json:"fields"`
	} `json:"variants"`
	Discriminator string   `json:"discriminator"`
	Values        []string `json:"values"`
}

type registryBodyFile struct {
	Scheme string       `json:"scheme"`
	Body   *bodySection `json:"body"`
	Common *bodySection `json:"common"`
}

func readRegistryJSON(t *testing.T, rel string, dst interface{}) bool {
	t.Helper()
	path := filepath.Join(registryBodyDir, rel)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("реестр не найден (%s) — контракт не синхронизирован", path)
		return false
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatalf("разбор %s: %v", path, err)
	}
	return true
}

// loadWarningCodes возвращает множество кодов, объявленных в warnings.json.
func loadWarningCodes(t *testing.T) map[string]bool {
	t.Helper()
	var f struct {
		Warnings map[string]json.RawMessage `json:"warnings"`
	}
	readRegistryJSON(t, "warnings.json", &f)
	codes := make(map[string]bool, len(f.Warnings))
	for code := range f.Warnings {
		codes[code] = true
	}
	return codes
}

// registryProtocolSchemes — схемы протоколов реестра. Список явный (тот же,
// что у загрузчика в core/config/registry): появление новой схемы должно быть
// осознанным, а не подхватываться обходом каталога молча.
var registryProtocolSchemes = []string{
	"anytls", "chain", "http", "hysteria", "hysteria2", "masque", "masque-client",
	"naive", "openconnect", "openvpn-client", "shadowsocks", "socks", "ssh", "tailscale",
	"trojan", "trusttunnel", "tuic", "vless", "vmess", "wireguard",
}

// registryBodyFiles — файлы реестра с секцией body и имена суб-схем, на
// которые из них можно ссылаться.
func registryBodyFiles(t *testing.T) map[string]*registryBodyFile {
	t.Helper()
	names := []string{"tls.json", "transports.json", "multiplex.json", "dialer.json"}
	for _, scheme := range registryProtocolSchemes {
		names = append(names, "protocols/"+scheme+".json")
	}
	out := make(map[string]*registryBodyFile, len(names))
	for _, name := range names {
		f := &registryBodyFile{}
		if !readRegistryJSON(t, name, f) {
			return nil
		}
		if f.Body == nil {
			t.Errorf("%s: нет секции body", name)
			continue
		}
		out[name] = f
	}
	return out
}

// knownRefs — имена суб-схем, допустимые в атрибуте ref.
var knownRefs = map[string]bool{
	"tls":           true,
	"transports":    true,
	"multiplex":     true,
	"dialer":        true,
	"dialer.common": true,
}

// walkFields обходит поля секции вглубь, вызывая fn на каждом с его путём.
//
// Запись wildcard "*" (контракт 1.1.122) — не поле и пропускается: её
// проверяет checkWildcards по сырому JSON.
func walkFields(prefix string, order []string, fields map[string]*bodyField, fn func(path string, f *bodyField)) {
	for _, name := range order {
		f := fields[name]
		if f == nil || name == registryWildcard {
			continue
		}
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		fn(path, f)
		if len(f.Fields) > 0 {
			walkFields(path, f.Order, f.Fields, fn)
		}
		if f.Items != nil {
			fn(path+"[]", f.Items)
			if len(f.Items.Fields) > 0 {
				walkFields(path+"[]", f.Items.Order, f.Items.Fields, fn)
			}
		}
	}
}

// checkOrderCoversFields сверяет order и fields в обе стороны.
func checkOrderCoversFields(t *testing.T, where string, order []string, fields map[string]*bodyField) {
	t.Helper()
	seen := make(map[string]bool, len(order))
	for _, name := range order {
		if seen[name] {
			t.Errorf("%s: order повторяет поле %q", where, name)
			continue
		}
		seen[name] = true
		if _, ok := fields[name]; !ok {
			t.Errorf("%s: order упоминает %q, которого нет в fields", where, name)
		}
	}
	missing := make([]string, 0, len(fields))
	for name := range fields {
		if !seen[name] {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	for _, name := range missing {
		t.Errorf("%s: поле %q есть в fields, но не упомянуто в order", where, name)
	}
	// Вложенные объекты — той же проверкой.
	for _, name := range order {
		f := fields[name]
		if f == nil {
			continue
		}
		if len(f.Fields) > 0 {
			checkOrderCoversFields(t, where+"."+name, f.Order, f.Fields)
		}
		if f.Items != nil && len(f.Items.Fields) > 0 {
			checkOrderCoversFields(t, where+"."+name+"[]", f.Items.Order, f.Items.Fields)
		}
	}
}

// TestRegistryBodyStructure — order/fields, типы, enum, ref, коды.
func TestRegistryBodyStructure(t *testing.T) {
	files := registryBodyFiles(t)
	if files == nil {
		return
	}
	codes := loadWarningCodes(t)

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		f := files[name]
		sections := map[string]*bodySection{"body": f.Body}
		if f.Common != nil {
			sections["common"] = f.Common
		}
		secNames := make([]string, 0, len(sections))
		for k := range sections {
			secNames = append(secNames, k)
		}
		sort.Strings(secNames)

		for _, secName := range secNames {
			sec := sections[secName]
			where := name + " " + secName
			if sec.Core == "" {
				t.Errorf("%s: пустой core — секция обязана называть тег ядра, по которому сверена", where)
			}
			// Вариантная форма (транспорты) и обычная.
			if len(sec.Variants) > 0 {
				if sec.Discriminator == "" {
					t.Errorf("%s: есть variants, но нет discriminator", where)
				}
				varNames := make([]string, 0, len(sec.Variants))
				for k := range sec.Variants {
					varNames = append(varNames, k)
				}
				sort.Strings(varNames)
				for _, v := range varNames {
					variant := sec.Variants[v]
					vWhere := where + " variant=" + v
					checkOrderCoversFields(t, vWhere, variant.Order, variant.Fields)
					walkFields("", variant.Order, variant.Fields, func(path string, fl *bodyField) {
						checkField(t, vWhere, path, fl, codes)
						if fl.Form != nil {
							checkFieldFormSanity(t, vWhere+" "+path+".form", fl)
						}
					})
				}
				continue
			}
			checkOrderCoversFields(t, where, sec.Order, sec.Fields)
			walkFields("", sec.Order, sec.Fields, func(path string, fl *bodyField) {
				checkField(t, where, path, fl, codes)
			})
			checkBodyRelations(t, where, sec.Relations, sec.Order, sec.Fields, codes)
			if sec.FieldsUnchecked != nil {
				t.Errorf("%s: атрибут fields_unchecked снят в 1.1.122 — эквивалент order: [\"*\"]", where)
			}
			checkBodyForm(t, where, strings.HasPrefix(name, "protocols/") && secName == "body", f.Scheme, sec, files)
		}
	}
	checkFieldRoles(t, files)
	checkCoreGates(t, files, codes)
	checkWildcards(t, files)
}

// registryWildcard — запись wildcard в fields и её слот в order.
const registryWildcard = "*"

// registryWildcardKeys — атрибуты, допустимые у записи "*": только тексты.
var registryWildcardKeys = map[string]bool{"desc_en": true, "desc_ru": true, "impl": true}

// registryFieldFormKeys — атрибуты `form` поля; registryBodyFormKeys — секции
// `form` тела. Правила формы живут ТОЛЬКО внутри `form`: те же имена на
// уровне поля (`block`, `visible_when`) санитайзер не читает, и правило
// молча перестало бы действовать.
var registryFieldFormKeys = map[string]bool{
	"block": true, "visible_when": true, "required": true, "required_unless": true, "min": true, "max": true,
	"exclude_variants": true, "exclude_fields": true, "implies": true,
	"multiline": true, "rows": true,
}
var registryBodyFormKeys = map[string]bool{"blocks": true, "choices": true, "fixed": true}

// checkWildcards — линтер wildcard по СЫРОМУ JSON (контракт 1.1.122):
// запись "*" несёт только тексты и обязана стоять в order своего объекта;
// "*" в путях связей и условий запрещён (там он ничего не адресует и
// правило молча не сработало бы); ключи `form` — только из словаря, а
// `block`/`visible_when`/`blocks`/`choices` вне `form` — ошибка.
func checkWildcards(t *testing.T, files map[string]*registryBodyFile) {
	t.Helper()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var raw map[string]interface{}
		if !readRegistryJSON(t, name, &raw) {
			return
		}
		for _, secName := range []string{"body", "common"} {
			sec, ok := raw[secName].(map[string]interface{})
			if !ok {
				continue
			}
			where := name + " " + secName
			if f, ok := sec["form"].(map[string]interface{}); ok {
				for k := range f {
					if !registryBodyFormKeys[k] {
						t.Errorf("%s: form.%s — вне словаря секции form (blocks|choices|fixed)", where, k)
					}
				}
			}
			walkRawWildcards(t, where, "", sec)
			walkRawPaths(t, where, sec, false)
		}
	}
}

// walkRawWildcards обходит объект с order/fields: запись "*" и ключи form.
func walkRawWildcards(t *testing.T, where, prefix string, obj map[string]interface{}) {
	t.Helper()
	fields, _ := obj["fields"].(map[string]interface{})
	order, _ := obj["order"].([]interface{})
	inOrder := map[string]bool{}
	for _, o := range order {
		if s, ok := o.(string); ok {
			inOrder[s] = true
		}
	}
	for name, v := range fields {
		f, _ := v.(map[string]interface{})
		path := name
		if prefix != "" {
			path = prefix + "." + name
		}
		if name == registryWildcard {
			for k := range f {
				if !registryWildcardKeys[k] {
					t.Errorf("%s %s: у записи \"*\" атрибут %q — разрешены только desc_en, desc_ru, impl", where, path, k)
				}
			}
			if !inOrder[name] {
				t.Errorf("%s %s: запись \"*\" не стоит в order — позиция в order задаёт слот эмиссии", where, path)
			}
			continue
		}
		if f == nil {
			continue
		}
		for _, k := range []string{"block", "visible_when", "blocks", "choices"} {
			if _, bad := f[k]; bad {
				t.Errorf("%s %s: %q вне form — правило формы живёт только внутри form", where, path, k)
			}
		}
		if form, ok := f["form"].(map[string]interface{}); ok {
			for k := range form {
				if !registryFieldFormKeys[k] {
					t.Errorf("%s %s: form.%s — вне словаря form поля", where, path, k)
				}
			}
		}
		walkRawWildcards(t, where, path, f)
		if items, ok := f["items"].(map[string]interface{}); ok {
			walkRawWildcards(t, where, path+"[]", items)
		}
	}
}

// walkRawPaths ищет "*" в путях связей и условий: в строках под ключами
// путей и в ключах карт вне `fields` (предикаты условий, `set` вариантов).
func walkRawPaths(t *testing.T, where string, v interface{}, pathCtx bool) {
	t.Helper()
	switch vv := v.(type) {
	case map[string]interface{}:
		for k, inner := range vv {
			if k == "fields" {
				if m, ok := inner.(map[string]interface{}); ok {
					for _, f := range m {
						walkRawPaths(t, where, f, false)
					}
				}
				continue
			}
			if k == "order" || k == "desc_en" || k == "desc_ru" || k == "impl" || k == "note" {
				continue
			}
			if hasWildcardSegment(k) {
				t.Errorf("%s: путь %q с \"*\" — в путях связей и условий wildcard запрещён", where, k)
			}
			walkRawPaths(t, where, inner, registryPathKeys[k])
		}
	case []interface{}:
		for _, it := range vv {
			walkRawPaths(t, where, it, pathCtx)
		}
	case string:
		if pathCtx && hasWildcardSegment(vv) {
			t.Errorf("%s: путь %q с \"*\" — в путях связей и условий wildcard запрещён", where, vv)
		}
	}
}

// registryPathKeys — атрибуты, значение которых — путь тела (или список путей).
var registryPathKeys = map[string]bool{
	"with": true, "path": true, "unless_set": true, "any_set": true, "set": true, "absent": true, "paths": true,
}

func hasWildcardSegment(p string) bool {
	for _, seg := range strings.Split(p, ".") {
		if seg == registryWildcard {
			return true
		}
	}
	return false
}

// checkBodyForm — линтер секции `form` и атрибутов `form` полей (контракт
// 1.1.122, общие секции, fixed и exclude_* — 1.1.123): форма — только у тела
// протокола; блоки объявлены, уникальны и не пусты; `block` поля (свой или
// унаследованный от ref-поля общей секции) из blocks, пустой — только у
// поля, которое рисует группа choices; пути visible_when, choices и fixed
// описаны (с учётом общих секций и сегмента 0 массива); set варианта пишет
// только пути своей группы; exclude_variants ⊆ values секции, exclude_fields
// описаны в секции; пути implies описаны и формой не рисуются; min <= max.
func checkBodyForm(t *testing.T, where string, protocolBody bool, scheme string, sec *bodySection, files map[string]*registryBodyFile) {
	t.Helper()
	walkFields("", sec.Order, sec.Fields, func(path string, fl *bodyField) {
		if fl.Form != nil {
			checkFieldFormSanity(t, where+" "+path+".form", fl)
		}
	})
	if !protocolBody {
		// Общая секция (tls, dialer.common): `form` у полей допустим —
		// блок им даёт ref-поле схемы; своей раскладки у секции нет.
		if sec.Form != nil {
			t.Errorf("%s: секция form ставится только у тела протокола", where)
		}
		return
	}
	if scheme == "" {
		scheme = strings.TrimSuffix(strings.TrimPrefix(where, "protocols/"), ".json body")
	}
	ex := expandFormFields(t, where, scheme, sec, files)
	if sec.Form == nil {
		for _, e := range ex.entries {
			if !e.shared {
				t.Errorf("%s: у поля %s есть form, а у тела нет секции form (blocks)", where, e.path)
				return
			}
		}
		return
	}
	blocks := map[string]bool{}
	if len(sec.Form.Blocks) == 0 {
		t.Errorf("%s: form.blocks пуст", where)
	}
	for _, b := range sec.Form.Blocks {
		if blocks[b] {
			t.Errorf("%s: form.blocks повторяет %q", where, b)
		}
		blocks[b] = true
	}
	used := map[string]bool{}
	inChoice := map[string]bool{}
	choiceIDs := map[string]bool{}
	for _, c := range sec.Form.Choices {
		cw := where + " form.choices[" + c.ID + "]"
		if c.ID == "" || choiceIDs[c.ID] {
			t.Errorf("%s: пустой или повторный id группы", cw)
		}
		choiceIDs[c.ID] = true
		used[c.Block] = true
		if !blocks[c.Block] {
			t.Errorf("%s: block %q не объявлен в form.blocks", cw, c.Block)
		}
		if len(c.Options) < 2 {
			t.Errorf("%s: меньше двух вариантов — выбирать не из чего", cw)
		}
		empty := 0
		optIDs := map[string]bool{}
		group := map[string]bool{}
		for _, o := range c.Options {
			for _, p := range o.Paths {
				group[p] = true
			}
		}
		for _, o := range c.Options {
			if o.ID == "" || optIDs[o.ID] {
				t.Errorf("%s: пустой или повторный id варианта %q", cw, o.ID)
			}
			optIDs[o.ID] = true
			if len(o.Paths) == 0 {
				empty++
			}
			for _, p := range o.Paths {
				inChoice[p] = true
				if !ex.known[p] {
					t.Errorf("%s: вариант %q: путь %q не описан в fields", cw, o.ID, p)
				}
			}
			for p := range o.Set {
				if !group[p] {
					t.Errorf("%s: вариант %q пишет %q вне paths группы — смена варианта его не очистит", cw, o.ID, p)
				}
			}
		}
		if empty > 1 {
			t.Errorf("%s: %d вариантов с пустыми paths — активный по умолчанию неоднозначен", cw, empty)
		}
	}
	for p := range sec.Form.Fixed {
		if !ex.known[p] {
			t.Errorf("%s: form.fixed: путь %q не описан в fields", where, p)
		}
		if inChoice[p] {
			t.Errorf("%s: form.fixed: путь %q занят группой выбора", where, p)
		}
	}
	drawn := map[string]bool{}
	for _, e := range ex.entries {
		drawn[e.path] = true
	}
	for _, e := range ex.entries {
		fw := where + " " + e.path + ".form"
		if e.f != nil && e.f.Form != nil {
			for p := range e.f.Form.Implies {
				if !ex.known[p] {
					t.Errorf("%s: implies: путь %q не описан в fields", fw, p)
				}
				if drawn[p] || inChoice[p] {
					t.Errorf("%s: implies: путь %q рисует форма — его перезапишет поле", fw, p)
				}
				if _, fixed := sec.Form.Fixed[p]; fixed {
					t.Errorf("%s: implies: путь %q — в form.fixed", fw, p)
				}
			}
		}
		if _, fixed := sec.Form.Fixed[e.path]; fixed {
			continue
		}
		if !e.container || e.discriminator {
			used[e.block] = true
		}
		if e.block == "" {
			if !inChoice[e.path] {
				t.Errorf("%s: без block (своего и от ref-поля) и вне form.choices — форма поле не нарисует", fw)
			}
		} else if !blocks[e.block] {
			t.Errorf("%s: block %q не объявлен в form.blocks", fw, e.block)
		}
		if e.f == nil || e.f.Form == nil {
			continue
		}
		if vw := e.f.Form.VisibleWhen; vw != nil {
			for _, p := range vw.AnySet {
				if !ex.known[p] {
					t.Errorf("%s: visible_when.any_set: путь %q не описан в fields", fw, p)
				}
			}
			for p := range vw.Values {
				if !ex.known[p] {
					t.Errorf("%s: visible_when: путь %q не описан в fields", fw, p)
				}
			}
		}
	}
	for _, b := range sec.Form.Blocks {
		if !used[b] {
			t.Errorf("%s: блок %q объявлен, но в нём нет ни одного поля формы схемы", where, b)
		}
	}
}

// checkFieldFormSanity — правила атрибута `form` одного поля, не зависящие
// от схемы.
func checkFieldFormSanity(t *testing.T, fw string, fl *bodyField) {
	t.Helper()
	ff := fl.Form
	if vw := ff.VisibleWhen; vw != nil {
		if len(vw.SourceKind) > 0 {
			t.Errorf("%s: visible_when.source_kind — у формы рода входа нет", fw)
		}
		checkBodyCondition(t, fw+".visible_when", vw)
	}
	if ff.RequiredUnless != nil && !ff.Required {
		t.Errorf("%s: required_unless без required — снимать нечего", fw)
	}
	if ff.Min != nil && ff.Max != nil && *ff.Min > *ff.Max {
		t.Errorf("%s: min %v больше max %v", fw, *ff.Min, *ff.Max)
	}
	if (ff.Min != nil || ff.Max != nil) && fl.Type != "int" && fl.Type != "uint16" {
		t.Errorf("%s: min/max формы у поля типа %q — диапазон осмыслен только у числа", fw, fl.Type)
	}
	if len(ff.ExcludeVariants) > 0 && fl.Ref != "transports" {
		t.Errorf("%s: exclude_variants — только у ref-поля на вариантную секцию", fw)
	}
	if len(ff.ExcludeFields) > 0 && (fl.Type != "ref" || fl.Ref == "transports" || strings.Contains(fl.Ref, ".")) {
		t.Errorf("%s: exclude_fields — только у ref-поля на общую секцию-объект", fw)
	}
	if fl.Type == "array" && (fl.Items == nil || fl.Items.Type != "object") {
		t.Errorf("%s: form у массива — только у массива объектов (форма правит элемент [0])", fw)
	}
}

// formEntry — поле формы схемы после раскрытия общих секций.
type formEntry struct {
	path          string
	f             *bodyField
	block         string
	shared        bool
	container     bool
	discriminator bool
}

type formExpansion struct {
	known   map[string]bool
	entries []formEntry
}

// expandFormFields раскрывает тело схемы так, как его видит форма: ref на
// общую секцию подставляется её полями (в форму они входят, только если у
// ref-поля есть form, и схема не в их forbidden_for), вариантная секция —
// дискриминатором и полями всех вариантов, массив объектов — элементом 0.
// known — все описанные пути (для проверки путей условий, choices, fixed).
func expandFormFields(t *testing.T, where, scheme string, sec *bodySection, files map[string]*registryBodyFile) formExpansion {
	t.Helper()
	ex := formExpansion{known: map[string]bool{}}
	shared := func(name string) *bodySection {
		if f := files[name+".json"]; f != nil {
			return f.Body
		}
		return nil
	}
	allowed := func(fl *bodyField) bool {
		for _, s := range fl.ForbiddenFor {
			if s == scheme {
				return false
			}
		}
		if len(fl.AllowedFor) > 0 {
			for _, s := range fl.AllowedFor {
				if s == scheme {
					return true
				}
			}
			return false
		}
		return true
	}
	var walk func(prefix string, order []string, fields map[string]*bodyField, inForm bool, block string, inShared bool, excluded map[string]bool)
	walk = func(prefix string, order []string, fields map[string]*bodyField, inForm bool, block string, inShared bool, excluded map[string]bool) {
		for _, name := range order {
			fl := fields[name]
			if fl == nil || name == registryWildcard {
				continue
			}
			path := name
			if prefix != "" {
				path = prefix + "." + name
			}
			ex.known[path] = true
			take := inForm && allowed(fl) && !excluded[path]
			if fl.Type == "ref" && !fl.Inline && !strings.HasPrefix(fl.Ref, "dialer.common") {
				sub := shared(fl.Ref)
				if sub == nil {
					continue
				}
				connected := take && fl.Form != nil
				subBlock := ""
				if connected {
					subBlock = fl.Form.Block
					ex.entries = append(ex.entries, formEntry{path: path, f: fl, block: fl.Form.Block, container: true})
				}
				excl := map[string]bool{}
				if fl.Form != nil {
					for _, x := range fl.Form.ExcludeFields {
						excl[path+"."+x] = true
						if !hasFieldPath(sub.Order, sub.Fields, x) {
							t.Errorf("%s %s.form.exclude_fields: путь %q не описан в секции %s", where, path, x, fl.Ref)
						}
					}
				}
				if len(sub.Variants) > 0 {
					dpath := path + "." + sub.Discriminator
					ex.known[dpath] = true
					if connected {
						ex.entries = append(ex.entries, formEntry{path: dpath, block: subBlock, shared: true, discriminator: true})
					}
					values := map[string]bool{}
					for _, v := range sub.Values {
						values[v] = true
					}
					if fl.Form != nil {
						for _, v := range fl.Form.ExcludeVariants {
							if !values[v] {
								t.Errorf("%s %s.form.exclude_variants: %q вне values секции %s", where, path, v, fl.Ref)
							}
						}
					}
					names := make([]string, 0, len(sub.Variants))
					for n := range sub.Variants {
						names = append(names, n)
					}
					sort.Strings(names)
					for _, n := range names {
						v := sub.Variants[n]
						walk(path, v.Order, v.Fields, connected, subBlock, true, excl)
					}
					continue
				}
				walk(path, sub.Order, sub.Fields, connected, subBlock, true, excl)
				continue
			}
			if take && fl.Form != nil {
				b := fl.Form.Block
				if b == "" {
					b = block
				}
				ex.entries = append(ex.entries, formEntry{
					path: path, f: fl, block: b, shared: inShared,
					container: fl.Type == "object" || fl.Type == "array",
				})
			}
			if len(fl.Fields) > 0 {
				walk(path, fl.Order, fl.Fields, take, block, inShared, excluded)
			}
			if fl.Items != nil && len(fl.Items.Fields) > 0 {
				// Массив объектов: форма правит элемент 0 (только при form у массива).
				walk(path+".0", fl.Items.Order, fl.Items.Fields, take && fl.Form != nil, block, inShared, excluded)
			}
		}
	}
	walk("", sec.Order, sec.Fields, true, "", false, map[string]bool{})
	return ex
}

// hasFieldPath — описан ли путь (от корня секции) в её полях.
func hasFieldPath(order []string, fields map[string]*bodyField, path string) bool {
	parts := strings.Split(path, ".")
	cur := fields
	for i, p := range parts {
		fl := cur[p]
		if fl == nil {
			return false
		}
		if i == len(parts)-1 {
			return true
		}
		cur = fl.Fields
	}
	return false
}

// checkCoreGates — линтер узлового гейта ядра и уровней (контракт 1.1.60):
// `on_core_unsupported` исполняется только при требовании, которое можно
// не выполнить (build_tag/min_core рядом), с кодом из warnings.json;
// `range_form` — только у awg_range; `level` — из словаря `levels` тела
// протокола.
func checkCoreGates(t *testing.T, files map[string]*registryBodyFile, codes map[string]bool) {
	t.Helper()
	checkAction := func(where string, a *bodyOnCoreUnsup, buildTag, minCore string) {
		if a == nil {
			return
		}
		// drop — поле верхнего уровня, узел остаётся (контракт 1.1.308).
		if a.Action != "drop_node" && !(a.Action == "drop" && strings.Contains(where, " body ") && !strings.Contains(where, "range_form")) {
			t.Errorf("%s: on_core_unsupported.action %q — нет такого действия", where, a.Action)
		}
		if a.Code == "" || !codes[a.Code] {
			t.Errorf("%s: on_core_unsupported.code %q нет в warnings.json", where, a.Code)
		}
		if buildTag == "" && minCore == "" {
			t.Errorf("%s: on_core_unsupported без build_tag/min_core — нечего не выполнить", where)
		}
	}
	for name, f := range files {
		protocol := strings.HasPrefix(name, "protocols/")
		sections := map[string]*bodySection{"body": f.Body, "common": f.Common}
		for secName, sec := range sections {
			if sec == nil {
				continue
			}
			where := name + " " + secName
			isBody := protocol && secName == "body"
			if !isBody && (sec.OnCoreUnsup != nil || len(sec.Levels) > 0 || sec.ExitCapable != nil) {
				t.Errorf("%s: on_core_unsupported/levels/exit_capable_when ставятся только у тела протокола", where)
			}
			if ec := sec.ExitCapable; ec != nil {
				// Условие судится по готовому телу: рода входа там нет, и
				// ветка source_kind не выполнилась бы никогда.
				if len(ec.SourceKind) > 0 {
					t.Errorf("%s: exit_capable_when.source_kind — у готового тела рода входа нет", where)
				}
				checkBodyCondition(t, where+" exit_capable_when", ec)
				known := collectPaths(sec.Order, sec.Fields)
				for _, p := range ec.AnySet {
					if !known[p] {
						t.Errorf("%s: exit_capable_when.any_set: путь %q не описан в fields", where, p)
					}
				}
			}
			checkAction(where, sec.OnCoreUnsup, sec.BuildTag, sec.MinCore)
			levels := map[string]bool{}
			for _, l := range sec.Levels {
				levels[l] = true
			}
			checkLevel := func(path, level string) {
				if level != "" && !levels[level] {
					t.Errorf("%s %s: level %q вне levels тела протокола", where, path, level)
				}
			}
			visit := func(path string, fl *bodyField) {
				checkAction(where+" "+path, fl.OnCoreUnsup, fl.BuildTag, fl.MinCore)
				checkLevel(path, fl.Level)
				if fl.LevelMark != "" && len(levels) == 0 {
					t.Errorf("%s %s: level_mark у схемы без levels", where, path)
				}
				if rf := fl.RangeForm; rf != nil {
					if fl.Type != "awg_range" {
						t.Errorf("%s %s: range_form у поля типа %q — только awg_range", where, path, fl.Type)
					}
					checkAction(where+" "+path+".range_form", rf.OnCoreUnsup, rf.BuildTag, rf.MinCore)
					checkLevel(path+".range_form", rf.Level)
				}
			}
			walkFields("", sec.Order, sec.Fields, visit)
			for vName, v := range sec.Variants {
				walkFields(vName, v.Order, v.Fields, visit)
			}
		}
	}
}

// registryFieldRoles — словарь атрибута `role` (контракт 1.1.59).
var registryFieldRoles = map[string]bool{"credential": true, "private_key": true, "variant": true}

// checkFieldRoles — линтер атрибута `role`: общий код находит поле по роли
// ПЕРВЫМ совпадением в order, поэтому вторая такая же роль у схемы молча
// осталась бы без действия, а роль во вложенном поле или в общей суб-схеме
// не нашлась бы вовсе (поиск идёт по верхнему уровню тела протокола).
func checkFieldRoles(t *testing.T, files map[string]*registryBodyFile) {
	t.Helper()
	for name, f := range files {
		topLevel := strings.HasPrefix(name, "protocols/")
		sections := map[string]*bodySection{"body": f.Body, "common": f.Common}
		for secName, sec := range sections {
			if sec == nil {
				continue
			}
			where := name + " " + secName
			seen := map[string]string{}
			visit := func(path string, fl *bodyField) {
				if fl.Role == "" {
					return
				}
				if !registryFieldRoles[fl.Role] {
					t.Errorf("%s %s: role %q вне словаря (credential|private_key|variant)", where, path, fl.Role)
				}
				if !topLevel || secName != "body" || strings.Contains(path, ".") {
					t.Errorf("%s %s: role ставится только у поля верхнего уровня тела протокола", where, path)
				}
				if fl.Role == "variant" {
					// Метка подписи — значение как есть: строка или член enum.
					if fl.Type != "string" && fl.Type != "enum" {
						t.Errorf("%s %s: role variant у поля типа %q — только string или enum", where, path, fl.Type)
					}
				} else if fl.Type != "string" && fl.Type != "listable_string" {
					t.Errorf("%s %s: role у поля типа %q — роль несёт строку", where, path, fl.Type)
				}
				if prev, dup := seen[fl.Role]; dup {
					t.Errorf("%s: role %q у двух полей (%s, %s) — действует только первое", where, fl.Role, prev, path)
				}
				seen[fl.Role] = path
			}
			walkFields("", sec.Order, sec.Fields, visit)
			for vName, v := range sec.Variants {
				walkFields(vName, v.Order, v.Fields, visit)
			}
		}
	}
}

// checkBodyRelations — линтер связей между несколькими полями (body.relations).
//
// Санитайзер неизвестный `kind` пропускает МОЛЧА (реестр вправе уехать вперёд
// кода), поэтому опечатка в виде связи тихо отключила бы правило — её ловим
// здесь, как и опечатку в `pattern`. Пути обязаны существовать: связь на
// несуществующее поле не сработает никогда и выглядит как рабочая.
func checkBodyRelations(t *testing.T, where string, rels []bodyRelation2, order []string, fields map[string]*bodyField, codes map[string]bool) {
	t.Helper()
	known := collectPaths(order, fields)
	for i, rel := range rels {
		full := fmt.Sprintf("%s relations[%d]", where, i)
		if !registryRelationKinds[rel.Kind] {
			t.Errorf("%s: kind %q вне словаря связей — санитайзер такую связь пропустит молча", full, rel.Kind)
		}
		if !registryRelationActions[rel.Action] {
			t.Errorf("%s: action %q вне словаря (warn|drop_node|drop)", full, rel.Action)
		}
		if rel.Action == "drop" && rel.Kind != "ordered" {
			t.Errorf("%s: action drop есть только у ordered — у %q санитайзер его не исполнит", full, rel.Kind)
		}
		if rel.Code == "" {
			t.Errorf("%s: без code — срабатывание связи было бы молчаливым", full)
		} else if !codes[rel.Code] && !registryPendingCodes[rel.Code] {
			t.Errorf("%s: код %q не объявлен в warnings.json", full, rel.Code)
		}
		if len(rel.Paths) < 2 {
			t.Errorf("%s: связь МЕЖДУ полями объявляет %d путь(ей) — паре хватило бы conflicts у поля", full, len(rel.Paths))
		}
		for _, p := range rel.Paths {
			if !known[p] {
				t.Errorf("%s: путь %q не описан в fields — связь не сработает никогда", full, p)
			}
		}
		// defaults перечисляет значение участника при отсутствии ключа, и
		// длина обязана совпадать: короткий список молча оставил бы часть
		// полей без дефолта ядра, то есть вне проверки.
		if len(rel.Defaults) > 0 && len(rel.Defaults) != len(rel.Paths) {
			t.Errorf("%s: defaults (%d) короче/длиннее paths (%d) — часть участников осталась бы без дефолта ядра",
				full, len(rel.Defaults), len(rel.Paths))
		}
		if rel.DescEn == "" || rel.DescRu == "" {
			t.Errorf("%s: нет desc_en/desc_ru — связь не попадёт в документацию", full)
		}
		// `cooccurrence` без условия санитайзер пропускает молча: связь,
		// срабатывающая на одном лишь наличии полей, ставила бы код каждому
		// узлу, у которого они есть, — заведомо не то, что имел в виду
		// реестр. Ловим здесь, иначе правило тихо не работает.
		if rel.Kind == "cooccurrence" && len(rel.When) == 0 {
			t.Errorf("%s: cooccurrence без when — санитайзер такую связь пропустит молча", full)
		}
		// Ключи `when` — либо путь из paths, либо служебный оператор с
		// ведущим `$`. Опечатка в пути дала бы условие, которое не выполнится
		// никогда, то есть снова молчащее правило.
		for k := range rel.When {
			if strings.HasPrefix(k, "$") {
				if !registryRelationWhenOps[k] {
					t.Errorf("%s: when: оператор %q вне словаря — санитайзер считает его невыполненным", full, k)
				}
				continue
			}
			if !known[k] {
				t.Errorf("%s: when: путь %q не описан в fields — условие не выполнится никогда", full, k)
			}
		}
	}
}

func checkField(t *testing.T, where, path string, f *bodyField, codes map[string]bool) {
	t.Helper()
	full := where + " " + path
	if !registryFieldTypes[f.Type] {
		t.Errorf("%s: тип %q вне словаря SPEC 131 §4", full, f.Type)
	}
	if f.Type == "enum" && len(f.Values) == 0 {
		t.Errorf("%s: type=enum без values", full)
	}
	if f.Type == "ref" && f.Ref == "" {
		t.Errorf("%s: type=ref без ref", full)
	}
	if f.Ref != "" && !knownRefs[f.Ref] && !knownRefs[refParent(f.Ref)] {
		t.Errorf("%s: ref %q не указывает ни на одну суб-схему реестра", full, f.Ref)
	}
	if f.Type == "array" && f.Items == nil {
		t.Errorf("%s: type=array без items", full)
	}
	if f.Format != "" && !registryFieldFormats[f.Format] {
		t.Errorf("%s: format %q вне словаря SPEC 131 §4", full, f.Format)
	}
	// pattern обязан компилироваться: невалидное выражение санитайзер
	// ПРОПУСКАЕТ (реестр вправе уехать вперёд кода), то есть опечатка в
	// контракте молча отключила бы проверку. Ловим её здесь.
	//
	// Диалект — общее подмножество Go RE2 и ECMAScript/Dart: конструкции, на
	// которых RE2 не спотыкается, но вторая сторона поведёт себя иначе,
	// перечислены явно. Совпадение по всей строке задают якоря в самом
	// выражении, поэтому их отсутствие — тоже ошибка: без них правило
	// проверяло бы ПОДстроку и пропускало мусор по краям.
	// absent_values — только непустые строки: атрибут повторяет ЛИТЕРАЛ ядра,
	// а пустую строку и так снимает omitAsUnset.
	for _, a := range f.AbsentValues {
		str, ok := a.(string)
		if !ok {
			t.Errorf("%s: absent_values содержит не строку (%T) — литерал ядра всегда строка", full, a)
			continue
		}
		if str == "" {
			t.Errorf("%s: absent_values содержит пустую строку — её снимает omitAsUnset, запись лишняя", full)
		}
	}
	if f.Pattern != "" {
		if _, err := regexp.Compile(f.Pattern); err != nil {
			t.Errorf("%s: pattern %q не компилируется: %v", full, f.Pattern, err)
		}
		if !strings.HasPrefix(f.Pattern, "^") || !strings.HasSuffix(f.Pattern, "$") {
			t.Errorf("%s: pattern %q без якорей ^…$ — правило проверяло бы подстроку", full, f.Pattern)
		}
		for _, bad := range []string{"(?=", "(?!", "(?<", "(?i)", "(?m)", "(?s)", "\\1", "\\2"} {
			if strings.Contains(f.Pattern, bad) {
				t.Errorf("%s: pattern %q содержит %q — вне общего подмножества RE2 и ECMAScript/Dart", full, f.Pattern, bad)
			}
		}
	}
	// Формат ЭЛЕМЕНТА списка. Проверяется тем же набором правил, что
	// `pattern`: выражение обязано компилироваться, стоять в якорях и лежать
	// в общем подмножестве RE2 и ECMAScript/Dart.
	if f.ItemPattern != "" {
		if _, err := regexp.Compile(f.ItemPattern); err != nil {
			t.Errorf("%s: item_pattern %q не компилируется: %v", full, f.ItemPattern, err)
		}
		if !strings.HasPrefix(f.ItemPattern, "^") || !strings.HasSuffix(f.ItemPattern, "$") {
			t.Errorf("%s: item_pattern %q без якорей ^…$ — правило проверяло бы подстроку элемента", full, f.ItemPattern)
		}
		for _, bad := range []string{"(?=", "(?!", "(?<", "(?i)", "(?m)", "(?s)", "\\1", "\\2"} {
			if strings.Contains(f.ItemPattern, bad) {
				t.Errorf("%s: item_pattern %q содержит %q — вне общего подмножества RE2 и ECMAScript/Dart", full, f.ItemPattern, bad)
			}
		}
		if !registryItemPatternTypes[f.Type] {
			t.Errorf("%s: item_pattern при type=%q — у скалярного поля элемента нет, правило не сработает ни разу", full, f.Type)
		}
	}
	if f.OnItemInvalid != nil {
		if f.ItemPattern == "" {
			t.Errorf("%s: on_item_invalid без item_pattern — реакция на то, чего никто не проверяет", full)
		}
		if !registryItemInvalidActions[f.OnItemInvalid.Action] {
			t.Errorf("%s: on_item_invalid.action %q вне словаря", full, f.OnItemInvalid.Action)
		}
		if f.OnItemInvalid.Code == "" {
			t.Errorf("%s: on_item_invalid без code — выброс элемента остался бы молчаливым", full)
		} else if !codes[f.OnItemInvalid.Code] && !registryPendingCodes[f.OnItemInvalid.Code] {
			t.Errorf("%s: on_item_invalid.code %q не объявлен в warnings.json", full, f.OnItemInvalid.Code)
		}
	}
	if fi := f.ItemForbidden; fi != nil {
		if !registryItemPatternTypes[f.Type] {
			t.Errorf("%s: item_forbidden при type=%q — у скалярного поля элемента нет", full, f.Type)
		}
		if len(fi.Values) == 0 {
			t.Errorf("%s: item_forbidden без values — запрещать нечего", full)
		}
		if fi.Code == "" || (!codes[fi.Code] && !registryPendingCodes[fi.Code]) {
			t.Errorf("%s: item_forbidden.code %q не объявлен в warnings.json", full, fi.Code)
		}
	}
	if len(f.Fields) > 0 && f.Type != "object" {
		t.Errorf("%s: fields заданы при type=%q (ожидался object)", full, f.Type)
	}
	// Коды: forbidden_for/allowed_for и связи.
	if len(f.ForbiddenFor) > 0 && f.Code == "" {
		t.Errorf("%s: forbidden_for без code", full)
	}
	if len(f.AllowedFor) > 0 && f.Code == "" {
		t.Errorf("%s: allowed_for без code", full)
	}
	if f.Code != "" && !codes[f.Code] && !registryPendingCodes[f.Code] {
		t.Errorf("%s: код %q не объявлен в warnings.json", full, f.Code)
	}
	// forbidden_codes переопределяет код запрета для отдельной схемы: исход у
	// схем разный (naive теряет настройку, QUIC — бессмыслицу). Схема, которой
	// поле НЕ запрещено, в словаре бессмысленна и означает опечатку.
	for scheme, code := range f.ForbiddenCodes {
		if !codes[code] && !registryPendingCodes[code] {
			t.Errorf("%s: forbidden_codes[%q] = %q не объявлен в warnings.json", full, scheme, code)
		}
		found := false
		for _, sc := range f.ForbiddenFor {
			if sc == scheme {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%s: forbidden_codes называет схему %q, которой поле не запрещено", full, scheme)
		}
	}
	if f.Normalize != "" && !registryNormalizeModes[f.Normalize] {
		t.Errorf("%s: normalize %q вне словаря SPEC 131 §4", full, f.Normalize)
	}
	if f.Normalize == "range_order" {
		// Своп границ осмыслен только у диапазона: у строки или числа
		// переставлять нечего, и флаг там означает опечатку.
		if f.Type != "awg_range" {
			t.Errorf("%s: normalize=range_order на поле типа %q — свопать границы можно только у awg_range", full, f.Type)
		}
		// Своп ТИХИЙ по определению (смысл диапазона не меняется), и код
		// рядом с ним противоречил бы самому правилу.
		if f.NormalizeCode != "" {
			t.Errorf("%s: normalize_code при range_order — своп границ смысла не меняет и кода не даёт", full)
		}
	}
	if f.NormalizeCode != "" {
		if f.Normalize == "" {
			t.Errorf("%s: normalize_code без normalize — сообщать не о чем", full)
		}
		if !codes[f.NormalizeCode] && !registryPendingCodes[f.NormalizeCode] {
			t.Errorf("%s: normalize_code %q не объявлен в warnings.json", full, f.NormalizeCode)
		}
	}
	if dw := f.DefaultWhen; dw != nil {
		if !dw.Absent {
			t.Errorf("%s: default_when без absent — иных условий санитайзер не знает", full)
		}
		if dw.Value == nil {
			t.Errorf("%s: default_when без value — подставлять нечего", full)
		}
		if dw.Code != "" && !codes[dw.Code] && !registryPendingCodes[dw.Code] {
			t.Errorf("%s: default_when.code %q не объявлен в warnings.json", full, dw.Code)
		}
		checkBodyCondition(t, full+" default_when", dw.When)
	}
	if mw := f.MaxWhen; mw != nil {
		if mw.Max == nil {
			t.Errorf("%s: max_when без max — потолка нет", full)
		}
		if mw.Code == "" {
			t.Errorf("%s: max_when без code — замена значения была бы молчаливой", full)
		} else if !codes[mw.Code] && !registryPendingCodes[mw.Code] {
			t.Errorf("%s: max_when.code %q не объявлен в warnings.json", full, mw.Code)
		}
		// Потолок ВСЕГДА условный: безусловный выражается обычным `max`, и
		// правило без `when` сняло бы поле у всех, кому оно не адресовано
		// (у mtu — у каждого обычного WireGuard-узла).
		if mw.When == nil {
			t.Errorf("%s: max_when без when — безусловный потолок пишется обычным max", full)
		}
		checkBodyCondition(t, full+" max_when", mw.When)
		// Исключение по входу и код-уведомление ходят парой: без кода
		// сохранение завышенного значения стало бы молчаливым, а код без
		// исключения некому поставить.
		if mw.Keep && len(mw.ExceptSources) > 0 {
			t.Errorf("%s: max_when.keep вместе с except_sources — исключать нечего", full)
		}
		if len(mw.ExceptSources) > 0 && mw.NoteCode == "" {
			t.Errorf("%s: max_when.except_sources без note_code — исключение было бы молчаливым", full)
		}
		if mw.NoteCode != "" {
			if len(mw.ExceptSources) == 0 {
				t.Errorf("%s: max_when.note_code без except_sources — код ставить некому", full)
			}
			if !codes[mw.NoteCode] && !registryPendingCodes[mw.NoteCode] {
				t.Errorf("%s: max_when.note_code %q не объявлен в warnings.json", full, mw.NoteCode)
			}
		}
		for _, src := range mw.ExceptSources {
			if !registryNodeSources[src] {
				t.Errorf("%s: max_when.except_sources называет вход %q вне словаря sources", full, src)
			}
		}
	}
	if cw := f.CoerceWhen; cw != nil {
		// Замена годного значения — всегда условная и всегда с кодом:
		// безусловная выражается сужением values, молчаливая запрещена.
		if len(cw.Values) == 0 || cw.Value == nil {
			t.Errorf("%s: coerce_when без values/value — менять нечего", full)
		}
		if cw.When == nil {
			t.Errorf("%s: coerce_when без when — безусловная замена пишется сужением values", full)
		}
		if cw.Code == "" || (!codes[cw.Code] && !registryPendingCodes[cw.Code]) {
			t.Errorf("%s: coerce_when.code %q не объявлен в warnings.json", full, cw.Code)
		}
		if f.Type == "enum" && len(f.Values) > 0 && cw.Value != nil {
			ok := false
			for _, v := range f.Values {
				if fmt.Sprintf("%v", v) == fmt.Sprintf("%v", cw.Value) {
					ok = true
					break
				}
			}
			if !ok {
				t.Errorf("%s: coerce_when подставляет %v — значения нет в values", full, cw.Value)
			}
		}
		checkBodyCondition(t, full+" coerce_when", cw.When)
	}
	if oh := f.OnHopRequired; oh != nil {
		if oh.Action != "unstrip" {
			t.Errorf("%s: on_hop_required.action %q вне словаря (unstrip)", full, oh.Action)
		}
		if !codes[oh.Code] {
			t.Errorf("%s: on_hop_required.code %q не объявлен в warnings.json", full, oh.Code)
		}
	}
	if mw := f.MinWhen; mw != nil {
		if mw.Min == nil {
			t.Errorf("%s: min_when без min — порога нет", full)
		}
		if mw.Code == "" {
			t.Errorf("%s: min_when без code — снятие поля было бы молчаливым", full)
		} else if !codes[mw.Code] && !registryPendingCodes[mw.Code] {
			t.Errorf("%s: min_when.code %q не объявлен в warnings.json", full, mw.Code)
		}
		if !registryMinWhenActions[mw.Action] {
			t.Errorf("%s: min_when.action %q вне словаря (drop|drop_node)", full, mw.Action)
		}
		// Минимум ВСЕГДА условный — ровно как потолок: безусловный
		// записывается обычным `min`, а правило без `when` сняло бы поле у
		// всех, кому оно не адресовано (у s1..s4 — у каждого AmneziaWG-узла
		// без защиты заголовков, то есть почти у всех).
		if mw.When == nil {
			t.Errorf("%s: min_when без when — безусловный порог пишется обычным min", full)
		}
		checkBodyCondition(t, full+" min_when", mw.When)
		// absent_is_zero осмыслен только у числового поля: у строки
		// «отсутствует» не значит «ноль», и порог там читался бы наугад.
		if mw.AbsentIsZero && f.Type != "int" && f.Type != "uint16" && f.Type != "awg_range" {
			t.Errorf("%s: min_when.absent_is_zero на поле типа %q — «нет ключа = 0» осмысленно только у числа", full, f.Type)
		}
	}
	for i, adv := range f.Advisory {
		if adv.Code == "" {
			t.Errorf("%s: advisory[%d] без code", full, i)
		} else if !codes[adv.Code] && !registryPendingCodes[adv.Code] {
			t.Errorf("%s: advisory-код %q не объявлен в warnings.json", full, adv.Code)
		}
		if len(adv.Values) == 0 && len(adv.Except) == 0 {
			t.Errorf("%s: advisory[%d] без values и без except", full, i)
		}
		if len(adv.Values) > 0 && len(adv.Except) > 0 {
			t.Errorf("%s: advisory[%d] объявляет и values, и except — правило читается двояко", full, i)
		}
		// advisory-значение обязано быть в enum: иначе оно не «принимается с
		// кодом», а снимается. То же и для except: исключение из правила
		// «все, кроме этих» обязано быть значением, которое вообще бывает.
		//
		// Проверка идёт ТОЛЬКО по полям, которые перечисляют значения сами.
		// У bool домен закрыт типом, а не списком: `values` там пуст (и
		// заполнять его парой true/false незачем — ограничение проверяет не
		// список, а coerce). Требовать вхождения в пустой список значило бы
		// запретить advisory на bool вовсе — ровно так отвергался tls.insecure,
		// единственная форма которого «код на значении true» (контракт 1.1.6).
		if len(f.Values) > 0 {
			for _, av := range append(append([]interface{}{}, adv.Values...), adv.Except...) {
				found := false
				for _, v := range f.Values {
					if fmt.Sprintf("%v", v) == fmt.Sprintf("%v", av) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("%s: advisory-значение %v отсутствует в values", full, av)
				}
			}
		} else if f.Type != "bool" {
			t.Errorf("%s: advisory[%d] на поле без values и не bool — домен значений неизвестен", full, i)
		}
	}
	if oi := f.OnInvalid; oi != nil {
		if !registryOnInvalidActions[oi.Action] {
			t.Errorf("%s: on_invalid.action %q вне словаря SPEC 131 §3.2", full, oi.Action)
		}
		if oi.Action == "coerce" && oi.Value == nil {
			t.Errorf("%s: on_invalid.action=coerce без value — санитайзеру нечем заменить", full)
		}
		if oi.Action != "coerce" && oi.Value != nil {
			t.Errorf("%s: on_invalid.value задан при action=%q (value осмыслен только у coerce)", full, oi.Action)
		}
		// unwrap: имя члена обёртки обязательно, и ключ/else_code — только у него.
		if oi.Action == "unwrap" && oi.Key == "" {
			t.Errorf("%s: on_invalid.action=unwrap без key — нечего разворачивать", full)
		}
		if oi.Action != "unwrap" && (oi.Key != "" || oi.ElseCode != "") {
			t.Errorf("%s: on_invalid.key/else_code заданы при action=%q (осмыслены только у unwrap)", full, oi.Action)
		}
		if oi.ElseCode != "" && !codes[oi.ElseCode] && !registryPendingCodes[oi.ElseCode] {
			t.Errorf("%s: on_invalid.else_code %q не объявлен в warnings.json", full, oi.ElseCode)
		}
		if oi.Code == "" {
			t.Errorf("%s: on_invalid без code — деградация была бы молчаливой", full)
		} else if !codes[oi.Code] && !registryPendingCodes[oi.Code] {
			t.Errorf("%s: код деградации %q не объявлен в warnings.json", full, oi.Code)
		}
		// coerce обязан подставлять значение, которое ядро примет.
		if oi.Action == "coerce" && f.Type == "enum" && len(f.Values) > 0 {
			ok := false
			for _, v := range f.Values {
				if fmt.Sprintf("%v", v) == fmt.Sprintf("%v", oi.Value) {
					ok = true
					break
				}
			}
			if !ok {
				t.Errorf("%s: on_invalid подставляет %v — значения нет в values, ядро отвергнет весь конфиг",
					full, oi.Value)
			}
		}
	}
	for _, rel := range f.Conflicts {
		if rel.With == "" {
			t.Errorf("%s: conflicts без with", full)
		}
		if !codes[rel.Code] {
			t.Errorf("%s: код конфликта %q не объявлен в warnings.json", full, rel.Code)
		}
	}
	for _, rel := range f.Requires {
		if rel.Path == "" {
			t.Errorf("%s: requires без path", full)
		}
		if rel.Set != nil && rel.Equals != nil {
			t.Errorf("%s: requires с set и equals сразу — материализуется только наличие", full)
		}
		if !codes[rel.Code] {
			t.Errorf("%s: код требования %q не объявлен в warnings.json", full, rel.Code)
		}
	}
	// Описания для документации: генератор W4 берёт их отсюда.
	if f.Skip == "" && f.Type != "ref" {
		if f.DescEn == "" || f.DescRu == "" {
			t.Errorf("%s: нет desc_en/desc_ru — поле не попадёт в документацию", full)
		}
	}
}

// ---------- сверка с core_schema.draft.json ----------

type draftField struct {
	Ref    string `json:"ref"`
	Client *bool  `json:"client"`
}

type draftSchema struct {
	Common map[string]struct {
		Fields map[string]draftField `json:"fields"`
	} `json:"common"`
	TLS      struct{ Fields map[string]draftField } `json:"tls"`
	UTLS     struct{ Fields map[string]draftField } `json:"utls"`
	Reality  struct{ Fields map[string]draftField } `json:"reality"`
	ECH      struct{ Fields map[string]draftField } `json:"ech"`
	Multiplx struct{ Fields map[string]draftField } `json:"multiplex"`
	Brutal   struct{ Fields map[string]draftField } `json:"brutal"`
	QUIC     struct{ Fields map[string]draftField } `json:"quic_options"`
	AWG      struct{ Fields map[string]draftField } `json:"amneziawg"`
	Peer     struct{ Fields map[string]draftField } `json:"wireguard_peer"`
	Trans    map[string]json.RawMessage             `json:"transports"`
	Types    map[string]struct {
		Fields map[string]draftField `json:"fields"`
	} `json:"types"`
}

func loadDraft(t *testing.T) *draftSchema {
	t.Helper()
	data, err := os.ReadFile(coreSchemaDraft)
	if err != nil {
		t.Skipf("core_schema.draft.json не найден (%s)", coreSchemaDraft)
		return nil
	}
	d := &draftSchema{}
	if err := json.Unmarshal(data, d); err != nil {
		t.Fatalf("разбор core_schema.draft.json: %v", err)
	}
	return d
}

// collectPaths собирает плоское множество имён полей секции (верхний уровень
// и вложенные объекты — отдельными записями по короткому имени).
func collectPaths(order []string, fields map[string]*bodyField) map[string]bool {
	out := map[string]bool{}
	walkFields("", order, fields, func(path string, f *bodyField) {
		parts := strings.Split(path, ".")
		out[parts[len(parts)-1]] = true
		out[path] = true
	})
	return out
}

// TestRegistryBodyCoversCoreSchema — каждое поле ядра описано либо помечено skip.
func TestRegistryBodyCoversCoreSchema(t *testing.T) {
	draft := loadDraft(t)
	if draft == nil {
		return
	}
	files := registryBodyFiles(t)
	if files == nil {
		return
	}

	// Суб-схемы: где искать поля ядра.
	tlsFile := files["tls.json"]
	tlsPaths := collectPaths(tlsFile.Body.Order, tlsFile.Body.Fields)
	checkDraftCoverage(t, "tls", draft.TLS.Fields, tlsPaths, nil)
	checkDraftCoverage(t, "tls.utls", draft.UTLS.Fields, tlsPaths, nil)
	checkDraftCoverage(t, "tls.reality", draft.Reality.Fields, tlsPaths, nil)
	checkDraftCoverage(t, "tls.ech", draft.ECH.Fields, tlsPaths, nil)

	muxFile := files["multiplex.json"]
	muxPaths := collectPaths(muxFile.Body.Order, muxFile.Body.Fields)
	checkDraftCoverage(t, "multiplex", draft.Multiplx.Fields, muxPaths, nil)
	checkDraftCoverage(t, "multiplex.brutal", draft.Brutal.Fields, muxPaths, nil)

	dialerFile := files["dialer.json"]
	dialerPaths := collectPaths(dialerFile.Body.Order, dialerFile.Body.Fields)
	if dialerFile.Common != nil {
		for k := range collectPaths(dialerFile.Common.Order, dialerFile.Common.Fields) {
			dialerPaths[k] = true
		}
	}
	checkDraftCoverage(t, "common.server", draft.Common["server"].Fields, dialerPaths, nil)
	checkDraftCoverage(t, "common.dialer", draft.Common["dialer"].Fields, dialerPaths, dialerFile.Body.Skipped)

	// Транспорты: по варианту на тип.
	transFile := files["transports.json"]
	for _, name := range []string{"http", "ws", "quic", "grpc", "httpupgrade", "xhttp", "xmux"} {
		raw, ok := draft.Trans[name]
		if !ok {
			continue
		}
		var v struct {
			Fields map[string]draftField `json:"fields"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatalf("разбор transports.%s из драфта: %v", name, err)
		}
		variantName := name
		if name == "xmux" {
			variantName = "xhttp" // xmux — вложенный объект внутри xhttp
		}
		variant := transFile.Body.Variants[variantName]
		if variant == nil {
			t.Errorf("transports.json: нет варианта %q", variantName)
			continue
		}
		checkDraftCoverage(t, "transport."+name, v.Fields,
			collectPaths(variant.Order, variant.Fields), nil)
	}

	// Протоколы.
	schemeFile := map[string]string{
		"vless": "vless", "vmess": "vmess", "trojan": "trojan",
		"shadowsocks": "shadowsocks", "hysteria": "hysteria", "hysteria2": "hysteria2",
		"tuic": "tuic", "anytls": "anytls", "naive": "naive", "socks": "socks",
		"http": "http", "ssh": "ssh", "masque": "masque", "chain": "chain",
		"wireguard": "wireguard", "tailscale": "tailscale",
	}
	schemes := make([]string, 0, len(schemeFile))
	for s := range schemeFile {
		schemes = append(schemes, s)
	}
	sort.Strings(schemes)

	for _, scheme := range schemes {
		typ, ok := draft.Types[scheme]
		if !ok {
			t.Errorf("core_schema.draft.json: нет типа %q", scheme)
			continue
		}
		file := files["protocols/"+schemeFile[scheme]+".json"]
		if file == nil {
			continue
		}
		paths := collectPaths(file.Body.Order, file.Body.Fields)
		// Плоско встроенные группы: _quic и _awg разворачиваются в корень.
		fields := map[string]draftField{}
		for k, v := range typ.Fields {
			if k == "_quic" {
				for qk, qv := range draft.QUIC.Fields {
					fields[qk] = qv
				}
				continue
			}
			if k == "_awg" {
				for ak, av := range draft.AWG.Fields {
					fields[ak] = av
				}
				continue
			}
			fields[k] = v
		}
		if _, wild := file.Body.Fields[registryWildcard]; wild {
			// Тело с wildcard (контракт 1.1.122) описывает поля ядра
			// ВЫБОРОЧНО: остальные идут насквозь. Здесь сверяется только
			// «описанное ⊆ структура ядра».
			checkDescribedInDraft(t, scheme, file.Body, fields, dialerPaths)
			continue
		}
		checkDraftCoverage(t, scheme, fields, paths, file.Body.Skipped)
		// Пиры wireguard — вложенный массив.
		if scheme == "wireguard" {
			checkDraftCoverage(t, "wireguard.peers[]", draft.Peer.Fields, paths, nil)
		}
	}

	// Протоколы с wildcard вне списка выше (openvpn-client, openconnect):
	// полного покрытия от них не требуется. Если драфт знает тип — описанное
	// обязано в нём быть; иначе сверять не с чем.
	for _, scheme := range registryProtocolSchemes {
		if _, listed := schemeFile[scheme]; listed {
			continue
		}
		file := files["protocols/"+scheme+".json"]
		if file == nil || file.Body == nil {
			continue
		}
		if _, wild := file.Body.Fields[registryWildcard]; !wild {
			continue
		}
		typ, ok := draft.Types[scheme]
		if !ok {
			t.Logf("%s: тела с wildcard нет в core_schema.draft.json — «описанное ⊆ ядро» сверять не с чем", scheme)
			continue
		}
		checkDescribedInDraft(t, scheme, file.Body, typ.Fields, dialerPaths)
	}
}

// checkDescribedInDraft — для тела с wildcard: каждое описанное поле
// верхнего уровня есть в структуре ядра (драфт) либо пришло из dialer.
func checkDescribedInDraft(t *testing.T, scheme string, body *bodySection, draftFields map[string]draftField, dialerPaths map[string]bool) {
	t.Helper()
	for _, name := range body.Order {
		f := body.Fields[name]
		if f == nil || name == registryWildcard || f.Type == "ref" {
			continue
		}
		if _, ok := draftFields[name]; ok || dialerPaths[name] {
			continue
		}
		t.Errorf("%s: описанное поле %q не найдено в структуре ядра (%s)", scheme, name, coreSchemaDraft)
	}
}

// checkDraftCoverage требует, чтобы каждое поле драфта было в реестре или в skipped.
func checkDraftCoverage(t *testing.T, where string, draftFields map[string]draftField, registryPaths map[string]bool, skipped map[string]string) {
	t.Helper()
	names := make([]string, 0, len(draftFields))
	for name := range draftFields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if registryPaths[name] {
			continue
		}
		if skipped != nil {
			if reason, ok := skipped[name]; ok {
				if strings.TrimSpace(reason) == "" {
					t.Errorf("%s: поле %q помечено skip без причины", where, name)
				}
				continue
			}
		}
		t.Errorf("%s: поле ядра %q не описано в реестре и не помечено skip (%s)",
			where, name, fmt.Sprintf("источник — %s", coreSchemaDraft))
	}
}

// refParent — для ссылки на поле внутри суб-схемы (`dialer.common.network`)
// возвращает саму суб-схему (`dialer.common`); иные ссылки — как есть.
func refParent(ref string) string {
	i := strings.LastIndex(ref, ".")
	if i <= 0 {
		return ref
	}
	return ref[:i]
}

// registryMapperKinds — словарь вида перевода секции mapper.
//
// Секция описательная: в рантайме её не исполняет никто, её читает только
// генератор документации. Именно поэтому линтер здесь строже обычного — у
// неверной записи нет ни одного шанса упасть на тесте конвейера, она просто
// молча соврёт в документации.
var registryMapperKinds = map[string]bool{
	// structure — решение о НАЛИЧИИ или форме блока: отсутствие ключа
	// санитайзеру неотличимо от «не задано» (security=none → нет tls).
	"structure": true,
	// spelling — то же значение, записанное в чужом диалекте
	// (HelloChrome_120 → chrome).
	"spelling": true,
	// split — один вход разворачивается в несколько полей тела
	// (?ed=N → max_early_data + early_data_header_name).
	"split": true,
	// default — материализация дефолта-КОНВЕНЦИИ, а не дефолта ядра
	// (пустой fp → random). От default_when отличается основанием: там ядро
	// без поля не работает, здесь работает, но обе стороны договорились.
	"default": true,
	// drop — вход осознанно не доезжает до тела (packetEncoding=none).
	"drop": true,
}

// mapperRule — запись секции mapper.
type mapperRule struct {
	ID        string   `json:"id"`
	AppliesTo []string `json:"applies_to"`
	From      string   `json:"from"`
	To        string   `json:"to"`
	Kind      string   `json:"kind"`
	Code      string   `json:"code"`
	DescEn    string   `json:"desc_en"`
	DescRu    string   `json:"desc_ru"`
	Impl      string   `json:"impl"`
}

// TestRegistryMapperSection — линтер секции mapper: id уникален по всему
// реестру, kind из словаря, code объявлен в warnings.json, desc_en непуст,
// applies_to называет существующие схемы.
func TestRegistryMapperSection(t *testing.T) {
	codes := loadWarningCodes(t)

	// `group` секции body не имеет (это не узел, а состав из чужих тегов), но
	// структурные переводы у неё есть — поэтому mapper читается шире, чем
	// список схем с телом.
	mapperSchemes := append(append([]string{}, registryProtocolSchemes...), "group")
	sort.Strings(mapperSchemes)

	names := []string{"tls.json", "transports.json"}
	for _, scheme := range mapperSchemes {
		names = append(names, "protocols/"+scheme+".json")
	}

	schemes := make(map[string]bool, len(mapperSchemes))
	for _, s := range mapperSchemes {
		schemes[s] = true
	}

	seen := map[string]string{} // id → файл, где он уже встретился
	total := 0
	for _, name := range names {
		var f struct {
			Mapper []mapperRule `json:"mapper"`
		}
		if !readRegistryJSON(t, name, &f) {
			return
		}
		shared := name == "tls.json" || name == "transports.json"
		for _, r := range f.Mapper {
			total++
			where := fmt.Sprintf("%s mapper[%s]", name, r.ID)
			if strings.TrimSpace(r.ID) == "" {
				t.Errorf("%s: пустой id", name)
				continue
			}
			if prev, ok := seen[r.ID]; ok {
				t.Errorf("%s: id %q уже объявлен в %s", name, r.ID, prev)
			}
			seen[r.ID] = name

			if !registryMapperKinds[r.Kind] {
				t.Errorf("%s: kind %q вне словаря", where, r.Kind)
			}
			if strings.TrimSpace(r.From) == "" || strings.TrimSpace(r.To) == "" {
				t.Errorf("%s: from/to обязаны быть непустыми", where)
			}
			// desc_en уходит в англоязычную документацию: без него страница
			// покажет правило без объяснения.
			if strings.TrimSpace(r.DescEn) == "" {
				t.Errorf("%s: пустой desc_en", where)
			}
			if r.Code != "" && !codes[r.Code] && !registryPendingCodes[r.Code] {
				t.Errorf("%s: код %q не объявлен в warnings.json", where, r.Code)
			}
			// Общее правило обязано называть схемы, к которым относится:
			// иначе документация не знает, на чью страницу его вывести.
			if shared && len(r.AppliesTo) == 0 {
				t.Errorf("%s: общее правило без applies_to", where)
			}
			if !shared && len(r.AppliesTo) > 0 {
				t.Errorf("%s: applies_to у схемного правила (оно и так относится к своей схеме)", where)
			}
			for _, s := range r.AppliesTo {
				if !schemes[s] {
					t.Errorf("%s: applies_to называет неизвестную схему %q", where, s)
				}
			}
		}
	}
	if total == 0 {
		t.Error("секция mapper пуста во всём реестре — структурные переводы описаны только в коде")
	}
}

// TestRegistryMapperCodesDeclared — каждый код СЕКЦИЙ-МАППЕРОВ объявлен
// в warnings.json.
//
// Почему отдельным проходом, а не внутри линтера тела: предмет другой.
// Линтер тела судит схему ТЕЛА узла и ходит по типизированным структурам
// (`body.fields.*.on_invalid.code` и родня). Коды мапперов живут в секции
// `mappers.*` — `unknown_key.code`, `params.*.on_present|on_invalid|
// on_no_match.code`, `ini_dialect.*.on_extra.code` — и до этого прохода их
// не собирал никто (Q133-65). Два живых кода доехали до узла, не имея в
// warnings.json ни заголовка, ни текста, ни подсказки «что делать»: UI
// такую деградацию нарисовать не может, то есть человек получал потерю
// без слов — ровно то, против чего заведён сам линтер.
//
// Обход рекурсивный и по СЫРОМУ JSON намеренно. Типизировать секцию
// мапперов значило бы завести второй её читатель рядом с движком и
// разойтись с ним на первой же новой записи; страж же обязан ловить код
// В ЛЮБОМ месте секции, включая те, которых сегодня ещё нет. Ключом
// считается любое поле с именем `code` и строковым значением — ровно так
// код и объявляется везде в реестре.
func TestRegistryMapperCodesDeclared(t *testing.T) {
	codes := loadWarningCodes(t)

	names := []string{"tls.json", "transports.json", "multiplex.json", "dialer.json"}
	for _, scheme := range registryProtocolSchemes {
		names = append(names, "protocols/"+scheme+".json")
	}

	seen := 0
	for _, name := range names {
		var f struct {
			Mappers json.RawMessage `json:"mappers"`
		}
		if !readRegistryJSON(t, name, &f) {
			return
		}
		if len(f.Mappers) == 0 {
			continue
		}
		var tree interface{}
		if err := json.Unmarshal(f.Mappers, &tree); err != nil {
			t.Fatalf("%s: разбор mappers: %v", name, err)
		}
		walkRegistryCodes(tree, "mappers", func(where, code string) {
			seen++
			if !codes[code] && !registryPendingCodes[code] {
				t.Errorf("%s %s: код %q не объявлен в warnings.json", name, where, code)
			}
		})
	}
	if seen == 0 {
		t.Error("в секциях mappers не найдено ни одного кода — страж смотрит не туда")
	}
}

// walkRegistryCodes зовёт fn на каждом поле `code` со строковым значением.
//
// Go 1.20-совместимо: ни generics поверх карт, ни maps/slices (win7-джоба
// собирает модуль тулчейном go1.20).
func walkRegistryCodes(v interface{}, path string, fn func(where, code string)) {
	switch t := v.(type) {
	case map[string]interface{}:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := path + "." + k
			if k == "code" {
				if s, ok := t[k].(string); ok && strings.TrimSpace(s) != "" {
					fn(child, s)
					continue
				}
			}
			walkRegistryCodes(t[k], child, fn)
		}
	case []interface{}:
		for i := range t {
			walkRegistryCodes(t[i], fmt.Sprintf("%s[%d]", path, i), fn)
		}
	}
}

// TestRegistryWarningsHaveCauseAndFix — у каждого кода есть причина и хотя бы
// одно действие.
//
// Код без этой пары оставляет человека наедине с фактом «что-то сняли»: текст
// говорит, ЧТО случилось, но не говорит, откуда такое значение берётся и что с
// ним делать. Для info-кодов честный ответ «ничего делать не нужно» — тоже
// действие, и он обязан быть написан явно.
func TestRegistryWarningsHaveCauseAndFix(t *testing.T) {
	var f struct {
		Warnings map[string]struct {
			CauseEn string   `json:"cause_en"`
			CauseRu string   `json:"cause_ru"`
			FixEn   []string `json:"fix_en"`
			FixRu   []string `json:"fix_ru"`
		} `json:"warnings"`
	}
	if !readRegistryJSON(t, "warnings.json", &f) {
		return
	}
	codes := make([]string, 0, len(f.Warnings))
	for c := range f.Warnings {
		codes = append(codes, c)
	}
	sort.Strings(codes)

	for _, c := range codes {
		w := f.Warnings[c]
		if strings.TrimSpace(w.CauseEn) == "" {
			t.Errorf("%s: пустой cause_en — непонятно, откуда такое значение берётся", c)
		}
		if strings.TrimSpace(w.CauseRu) == "" {
			t.Errorf("%s: пустой cause_ru", c)
		}
		if len(w.FixEn) == 0 {
			t.Errorf("%s: пустой fix_en — человеку не сказано, что делать", c)
		}
		for i, fix := range w.FixEn {
			if strings.TrimSpace(fix) == "" {
				t.Errorf("%s: fix_en[%d] пуст", c, i)
			}
		}
		// Списки идут парой: UI берёт их по индексу языка, и разъехавшаяся
		// длина означала бы, что на одном языке совет пропал.
		if len(w.FixRu) != len(w.FixEn) {
			t.Errorf("%s: fix_ru (%d) и fix_en (%d) разной длины",
				c, len(w.FixRu), len(w.FixEn))
		}
	}
}
