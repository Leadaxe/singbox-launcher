// File parse_body.go — ЧИСТЫЙ парсер тела подписки (SPEC 118, PLAN §3.1).
//
// Единственное место разбора тела подписки в модели v7: fetch скачал тело —
// этот парсер разбирает его один раз, результат материализуется в
// Subscription.nodes[]. Без сети, без состояния, без тег-политики.
//
// Стадии в порядке применения к каждой записи (features/sources.md):
//  1. skip[] — отсечка до рождения узла (внутри per-format парсеров, как и
//     раньше);
//  2. дедуп по подписи полной эмиссии (dedup.accept, без тега и detour) —
//     строго ДО тегов; члены групп перепривязываются на выжившего
//     (collapsedInto);
//  3. уникализация СЫРЫХ тегов внутри тела (X, X-2) — StampNodeIdentity;
//     сперва ВСЕ узлы, затем группы тем же счётчиком (IDENTITY.md §1.3):
//     группа-тёзка узла получает X-2, где бы ни стояла в теле;
//     кап capN ограничивает число ПРИНЯТЫХ узлов по ходу стадий — реальный
//     предел разбора, не бейдж; достижение = Truncated.
//
// Здесь НЕТ (переезжает в эмиссию волны W4 или умирает):
//   - тег-политики prefix/postfix/mask (эмиссия);
//   - глобального MakeTagUnique (эмиссия);
//   - штамповку detour в тело (body чист от detour — роль у NodeLink);
//   - отбор выключенных узлов (роль у node.enabled).
//
// Волна W2 создаёт каркас как библиотеку (им пользуется миграция v6→v7);
// fetch-сервис переключается сюда в W3.
package subscription

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/linkmap"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/textnorm"
)

// Словарь Origin.Kind — единый со схемой v7 (state.OriginKind*): парсер
// порождает происхождение ровно в той форме, в которой оно хранится.
const (
	OriginKindURI     = state.OriginKindURI
	OriginKindSingbox = state.OriginKindSingbox
	OriginKindXray    = state.OriginKindXray
	OriginKindWGIni   = state.OriginKindWGIni
	OriginKindOvpn    = state.OriginKindOvpn
)

// NodeSourceFromOriginKind — ВХОД узла (configtypes.NodeSource*) по
// происхождению (Origin.Kind). ЕДИНСТВЕННЫЙ перевод между этими двумя
// словарями.
//
// Словари разные не по недосмотру: origin.kind отвечает на вопрос «чем узел
// чинить» (ссылка, .conf, JSON sing-box или Xray — они же лежат в state), а
// `sources` реестра — «кто сочинил значение» (там различимы ещё wgconf,
// amnezia и авторское `singbox`). Перевод нужен правилам значений с `except_sources`: тело в форме
// ядра человек или подписка написали сами, и лаунчер его не переписывает — он
// предупреждает (потолок MTU у AmneziaWG, решение владельца 18.09.2026).
//
// Перевод ОБЯЗАН быть один на оба пути — разбор подписки и пересчёт кодов при
// загрузке state. Две копии разъехались бы, и узел менял бы правила от
// перезапуска: ровно та болезнь, которую кампания и лечит.
//
// wg_ini → wgconf: .conf того же рода, что ссылка, его текст сочинял генератор
// провайдера, и правило там работает заменой.
func NodeSourceFromOriginKind(kind string) string {
	switch strings.TrimSpace(kind) {
	case OriginKindSingbox:
		// Вход `singbox` — только у авторского тела (контракт 1.1.87):
		// его назначает материализация своего узла, а не происхождение.
		return configtypes.NodeSourceOther
	case OriginKindXray:
		return configtypes.NodeSourceXray
	case OriginKindURI:
		return configtypes.NodeSourceURI
	case OriginKindWGIni:
		return configtypes.NodeSourceWGConf
	case OriginKindOvpn:
		return configtypes.NodeSourceOvpn
	}
	return ""
}

// ParsedBodyEntry — одна принятая запись тела: узел или провайдерская группа.
type ParsedBodyEntry struct {
	// RawTag — сырой тег, уникализированный в пределах тела (идентичность
	// узла в контейнере; merge-ключ волны W3).
	RawTag string
	// Num — порядковый номер принятой записи (1-based) — вход {$num}
	// эмиссионной тег-машины.
	Num int
	// Node — разобранный узел. У группы Scheme == configtypes.SchemeGroup.
	Node *configtypes.ParsedNode
	// OriginKind / OriginRaw — происхождение записи ("uri" — строка
	// URI-списка, "singbox" — тело узла в форме sing-box (у Xray-тела — его
	// перевод: парсер хранит результат разбора, не элемент Xray), "wg_ini" —
	// блок .conf, в том числе из vpn://-контейнера). Пустой kind =
	// пофрагментного происхождения нет (синтезированные группы Xray).
	OriginKind string
	OriginRaw  string
	// Группа: тип, default и члены ПО СЫРЫМ тегам (после дедупа и
	// перепривязки collapsedInto). У обычных узлов пусто.
	GroupType       string
	GroupDefaultRaw string
	MemberRawTags   []string
}

// RejectReasonProviderBanner — причина отбраковки записи-АНОНСА провайдера
// (SPEC 116 W13).
//
// Провайдеры вставляют в тело подписки строки-баннеры («Лучшие сервера»,
// «БЕЛЫЕ СПИСКИ В САМОМ НИЗУ»): это не узлы и никогда ими не были — это
// рубрикатор списка, написанный человеком для человека. Прежде такая строка
// отбраковывалась общим «unsupported scheme», и пользователь читал у своего
// же оглавления диагноз про схему, которой там нет и не подразумевалось.
//
// Ключ АНГЛИЙСКИЙ — как фразы эмиссионных деградаций: перевод живёт в
// `bin/locale/ru.json`, а в состоянии хранится ключ (иначе смена языка
// переписывала бы `nodes[]`).
const RejectReasonProviderBanner = "provider banner, not a server"

// isProviderBannerLine — строка тела, которая узлом не притворялась вовсе.
//
// Признак ровно один и намеренно узкий: в строке нет разделителя схемы
// `://`. Всё, что схему заявило, но не разобралось (`vless://` с пустым
// uuid, неизвестная схема `wtf://`), — это СЛОМАННЫЙ узел, и его причина
// обязана остаться технической: пользователю там нужно чинить, а не читать
// «это баннер».
func isProviderBannerLine(line string) bool {
	return !strings.Contains(line, "://")
}

// RejectReasonServiceRecord — причина отбраковки СЛУЖЕБНОЙ записи состава.
//
// Норма — contract/registry/source_kinds.json, ветка `uri_lines`,
// `service_schemes`: панели отдают одно тело сразу нескольким клиентам и
// подмешивают к ссылкам команды маршрутизации (`incy://routing/…`,
// `happ://routing/…`), повторяя их ещё и заголовком `Routing:`. Узлом такая
// запись не притворялась, а правила маршрутизации чужого клиента это
// приложение не исполняет.
//
// Прежде она отбраковывалась общим «unsupported scheme», и формально рабочая
// подписка показывала отказ на своём же служебном заголовке (наблюдалось: пять
// отказов при восьми живых узлах). Обращение — как с анонсом провайдера, но
// признак другой: у баннера схемы нет вовсе, а здесь схема есть и она
// ОПОЗНАНА как служебная. Ключ английский — как у баннера.
//
// Параметр {scheme} кода `service_record_ignored` берётся из исходника записи
// (`OriginRaw` едет в отбраковке целиком), а не выделяется здесь отдельным
// полем: строка отбраковки и без того несёт схему первой, а второе место, где
// она живёт, разошлось бы с первым.
const RejectReasonServiceRecord = "service routing record, not a server"

// serviceSchemePrefixes — схемы служебных записей и обязательный хвост за
// ними. Тихого игнора заслуживает не сама схема, а объявленное ею НАЗНАЧЕНИЕ:
// про `incy://routing/…` мы знаем, что это маршрутизация, а про `incy://`
// с чем-то другим не знаем ничего — и молчать о нём было бы обещанием, за
// которым ничего не стоит.
var serviceSchemePrefixes = []string{
	"incy://routing/",
	"happ://routing/",
}

// RejectReasonProviderBannerLink — причина отбраковки записи-БАННЕРА,
// притворившейся ссылкой.
//
// Отличается от RejectReasonProviderBanner ПРИЗНАКОМ, а не обращением: у
// баннера-строки схемы нет вовсе, а здесь ссылка синтаксически безупречна и
// выдаёт себя ЦЕЛЬЮ — адресом, который сервером не бывает. Панели пишут так
// сообщение об истёкшей подписке: Remnawave — `vless://…@0.0.0.0:1`
// (createFallbackHosts), 3x-ui — `socks://127.0.0.1:1080` (service.go:483),
// и при истечении эта запись бывает в теле ЕДИНСТВЕННОЙ.
//
// Ключ АНГЛИЙСКИЙ — как у остальных причин отбраковки: перевод живёт в
// `bin/locale/ru.json`, а в состоянии хранится ключ.
const RejectReasonProviderBannerLink = "provider notice, not a server"

// bannerTargets — объявление признака баннера из реестра
// (source_kinds.json, ветка `uri_lines`, `banner_targets`).
//
// Читается ОДИН РАЗ и лениво: список живёт в реестре, а не в этом файле, —
// иначе эвристика «что не бывает сервером» размазалась бы по коду и разошлась
// бы со второй стороной. Реестр не прочитался — предикат просто молчит:
// потерять узел из-за недоступного списка нельзя.
// sync.Once, а НЕ sync.OnceValue: последняя появилась в go1.21, а легаси-сборка
// Windows 7 идёт тулчейном go1.20 (см. tools/win7guard).
var (
	bannerTargetsOnce  sync.Once
	bannerTargetsValue *registry.BannerTargets
)

func bannerTargets() *registry.BannerTargets {
	bannerTargetsOnce.Do(func() {
		set, err := registry.LoadMappers()
		if err != nil || set == nil {
			return
		}
		for _, k := range set.SourceKindsByPriority() {
			if k.BannerTargets != nil {
				bannerTargetsValue = k.BannerTargets
				return
			}
		}
	})
	return bannerTargetsValue
}

// isProviderBannerNode — РАЗОБРАННАЯ запись, ведущая на цель, которая сервером
// не бывает (см. RejectReasonProviderBannerLink).
//
// Проверяется ПОСЛЕ разбора, а не по тексту строки: цель надо прочитать, а до
// чтения `vless://…@0.0.0.0:1` от годной ссылки ничем не отличается. Судится
// только АДРЕС: схема у баннера любая, а порт признаком не является — у 3x-ui
// он законный 1080.
func isProviderBannerNode(node *configtypes.ParsedNode) bool {
	if node == nil {
		return false
	}
	return bannerTargets().IsBannerHost(node.Server)
}

// providerBannerMessage — сообщение провайдера из ремарки записи.
//
// Ремарка после `#` есть ТО САМОЕ содержимое, ради которого баннер написан
// («⚠ Subscription expired»), и она уезжает параметром кода: отбраковать
// запись, выбросив её текст, значило бы скрыть от человека единственное, что
// провайдер хотел сказать.
func providerBannerMessage(node *configtypes.ParsedNode, raw string) string {
	if bt := bannerTargets(); bt == nil || bt.MessageFrom != "fragment" {
		return ""
	}
	if node != nil && node.Label != "" {
		return node.Label
	}
	if i := strings.Index(raw, "#"); i >= 0 && i+1 < len(raw) {
		if dec, err := url.QueryUnescape(raw[i+1:]); err == nil {
			return dec
		}
		return raw[i+1:]
	}
	return ""
}

// isServiceSchemeLine — строка состава со служебной схемой (см.
// RejectReasonServiceRecord). Регистронезависимо, как и остальные схемные
// предикаты реестра.
func isServiceSchemeLine(line string) bool {
	for _, p := range serviceSchemePrefixes {
		if len(line) >= len(p) && strings.EqualFold(line[:len(p)], p) {
			return true
		}
	}
	return false
}

// RejectedBodyRecord — запись тела, которую разобрать не удалось
// (SPEC 116 W11). Материализуется узлом kind=unsupported на СВОЕЙ позиции:
// пользователь видит, что провайдер прислал строку, которую мы не поняли, — и
// видит саму строку.
//
// Принятой записью она НЕ становится: `Num` не потребляет (нумерация {$num}
// считает принятые), кап не занимает, слот уникализации сырых тегов не берёт.
// Позиция запоминается индексом того места, где запись стояла среди ПРИНЯТЫХ:
// материализация вставляет её обратно ровно туда.
type RejectedBodyRecord struct {
	// After — сколько записей было принято ДО этой (0 = запись стояла первой).
	After int
	// Reason — почему не разобрали (текст парсера, он же едет в диагностику).
	Reason string
	// Code — машинный код причины из contract/registry/warnings.json (D-088).
	//
	// Необязателен: текст причины у каждой стороны свой (у нас это формат
	// ошибки Go), сравнивать его между приложениями бессмысленно, а код —
	// нормативен. Пути отбраковки, которым код ещё не назначен, оставляют
	// поле пустым — старые потребители (UI, материализация) читают Reason и
	// про Code не знают.
	Code string
	// OriginKind / OriginRaw — исходник записи байт в байт: «uri» — строка
	// списка. Запись без пофрагментного исходника сюда не попадает вовсе —
	// показывать было бы нечего.
	OriginKind string
	OriginRaw  string
}

// ParsedBody — результат чистого разбора тела.
type ParsedBody struct {
	Entries []*ParsedBodyEntry
	// Rejected — записи, которые разобрать не удалось, в порядке тела.
	Rejected []RejectedBodyRecord
	// Truncated — разбор упёрся в кап: удалять «исчезнувшие» узлы при merge
	// запрещено (SPEC 113-A).
	Truncated bool
	// Warnings — per-record деградации (битые записи, потерянные
	// группы-члены, пустые группы). Персистятся в updateStatus (W3).
	Warnings []string
	// WarningCodes — машинные коды тех из Warnings, которым код назначен
	// (warnings.json), по индексу строки. Текст остаётся запасным: UI
	// переводит по коду, а строка без кода показывается как есть.
	WarningCodes []BodyWarningCode
	// IgnoredSections — секции целого sing-box-конфига, которые импорт не
	// читает (route/dns/inbounds/...).
	IgnoredSections []string
}

// ParseSubscriptionBody разбирает ДЕКОДИРОВАННОЕ тело подписки.
//
// capN — реальный кап принятых записей (резолв «настройка подписки → дефолт
// настроек приложения» делает вызывающий); ≤0 → аварийный потолок. Сверху
// всегда клэмпится константой configtypes.MaxNodesPerSubscription.
func ParseSubscriptionBody(body []byte, skip []map[string]string, capN int) (*ParsedBody, error) {
	if capN <= 0 || capN > configtypes.MaxNodesPerSubscription {
		capN = configtypes.MaxNodesPerSubscription
	}

	res := &ParsedBody{}
	if len(body) == 0 {
		return res, fmt.Errorf("subscription: empty body")
	}

	contentStr := string(body)
	contentStr = strings.ReplaceAll(contentStr, "\r\n", "\n")
	contentStr = strings.ReplaceAll(contentStr, "\r", "\n")
	contentStr = strings.TrimSpace(contentStr)

	st := &bodyParseState{
		res:      res,
		capN:     capN,
		idCounts: make(map[string]int),
		dedup:    newSourceDedup(),
	}

	// Документ, который распаковщик движка печатает ссылками: ответ-объект
	// с ключами контейнера (`container_link`, контракт 1.1.176) и записи
	// «Метка: значение» (`label_records`, контракт 1.1.211). Узел на ссылку,
	// происхождение узла — эта ссылка; отказ записи — на своей позиции.
	if plans, err := linkmap.Planes(); err == nil {
		if recs, ok := linkmap.DocumentLinks(plans.Mappers(), contentStr); ok {
			st.acceptLabelRecords(recs, skip)
			st.finish()
			return res, nil
		}
	}

	bodyKind := ClassifySubscriptionBody(contentStr)

	// vpn:// — Amnezia-профиль: все WG/AWG-контейнеры (SPEC 103 §9.B12).
	// Ссылка — источник-контейнер, а не происхождение узла: origin каждого
	// узла — текст `.conf` из контейнера (wg_ini) с уже перенесёнными
	// значениями контейнера, самодостаточный для пересборки (контракт 1.1.72).
	if bodyKind == BodyKindVPNLink {
		vpnNodes, vpnOrigins, skippedContainers, vpnErr := parseAmneziaVPNLinkWithOrigins(contentStr, skip)
		if vpnErr != nil {
			st.warn(fmt.Sprintf("vpn:// body rejected: %v", vpnErr))
		} else {
			if skippedContainers > 0 {
				st.warn(fmt.Sprintf("vpn:// body: %d container(s) skipped", skippedContainers))
			}
			for i, node := range vpnNodes {
				st.accept(node, OriginKindWGIni, vpnOrigins[i])
			}
		}
		st.finish()
		return res, nil
	}

	// wg-quick .conf → канонические wireguard://-URI (SPEC 103 B11): разбор
	// INI один, в parseWireGuardURI.
	//
	// Ветка своя, а не подмена contentStr на строки URI, потому что
	// происхождением узла обязан стать ИСХОДНЫЙ блок INI, а не ссылка,
	// которую мы из него вывели (SPEC 119). При подмене origin штамповала
	// общая URI-ветка — и записывала туда наш собственный вывод: без
	// комментариев блока (метка локации, выключенные опции, запасной
	// Endpoint под решёткой) и без исходного порядка ключей. Такой узел
	// нельзя пересобрать из конфига провайдера: Regen разбирал бы нашу же
	// ссылку.
	// Профиль OpenVPN: тело целиком — один узел (контракт 1.1.251).
	if bodyKind == BodyKindOvpn {
		node, perr := ParseProfile(contentStr, "", skip)
		if perr != nil {
			st.warnRejected(perr)
			st.rejectCoded(perr.Error(), rejectCodeOf(perr), OriginKindOvpn, contentStr)
		} else if node != nil {
			st.accept(node, OriginKindOvpn, contentStr)
		}
		st.finish()
		return res, nil
	}

	if bodyKind == BodyKindWGConf {
		converted, skippedBlocks := WGConfBodyToConvertedBlocks(contentStr)
		if skippedBlocks > 0 {
			st.warn(fmt.Sprintf("wg-quick body: %d block(s) skipped (no [Peer] endpoint)", skippedBlocks))
		}
		if len(converted) == 0 {
			st.warn("wg-quick body: no usable [Interface] block")
		}
		for _, block := range converted {
			if st.capReached() {
				continue
			}
			// Блок, не ставший даже ссылкой (у [Peer] нет Endpoint), —
			// такая же запись состава, как битая строка URI-списка: узлом
			// kind=unsupported на СВОЕЙ позиции, с исходным текстом блока и
			// причиной (SPEC 116 W11). Раньше он лишь увеличивал счётчик
			// skippedBlocks и исчезал: в составе на одну запись меньше, в
			// origin.raw ничего, и починить провайдерский конфиг было не по
			// чему.
			if block.Err != nil {
				st.warnRejected(block.Err)
				st.rejectCoded(block.Err.Error(), rejectCodeOf(block.Err), OriginKindWGIni, block.Raw)
				continue
			}
			// Узел уже собран СЕКЦИЕЙ из самого блока (SPEC 133):
			// промежуточной ссылки в этом пути больше нет, и разбирать её
			// обратно значило бы терять код `wgconf_dns_ignored` и метку
			// из комментария [Peer].
			node := block.Node
			if node != nil && shouldSkipNode(node, skip) {
				continue // отсечено skip-фильтром
			}
			if node == nil {
				continue
			}
			st.accept(node, OriginKindWGIni, block.Raw)
		}
		st.finish()
		return res, nil
	}

	switch {
	case bodyKind.IsSingbox():
		importRes, err := ParseSingboxBody(contentStr, bodyKind, skip)
		if err != nil {
			st.warn(fmt.Sprintf("sing-box JSON body rejected: %v", err))
			break
		}
		res.IgnoredSections = importRes.IgnoredSections
		// Per-record деградации импорта (потерянные члены групп) — в общий
		// поток warnings разбора: fetch персистит их в updateStatus (Т3).
		for _, w := range importRes.Warnings {
			st.warn(w)
		}
		// Неразобранные записи импорта встают на СВОИ места между принятыми
		// (SPEC 116 W11): позиции ветка посчитала по своему списку узлов,
		// здесь они переводятся в нумерацию принятых.
		flushJSON := newJSONRejectFlusher(st, importRes.RejectedRecords())
		flushJSON(0)
		for i, node := range importRes.Nodes {
			// Исходный тег нужен группам для перепривязки состава на сырые
			// теги (bodyParseState.finish сопоставляет членов по SourceTag).
			if node != nil && node.SourceTag == "" {
				node.SourceTag = node.Tag
			}
			st.accept(node, OriginKindSingbox, marshalNodeOriginJSON(node))
			flushJSON(i + 1)
		}

	case bodyKind == BodyKindXrayArray || bodyKind == BodyKindXrayConfig:
		// Одиночный конфиг — массив из одного элемента: элементом у реестра
		// служит как раз целый конфиг, и второй ветви разбора ему не нужно.
		xrayBody := contentStr
		if bodyKind == BodyKindXrayConfig {
			xrayBody = XrayConfigToArray(contentStr)
		}
		// Причины отбраковки едут с самими записями (flushJSON ниже): вторая
		// строка о том же была бы без кода и читалась бы только по-английски.
		arrayNodes, _, xrayRejects, emptyGroups, err := parseNodesFromXrayJSONArrayFull(xrayBody, skip)
		// Группа-балансировщик без единого выжившего члена: исходника у неё
		// нет (синтезирована), поэтому не отбраковка, а код уровня тела.
		for _, tag := range emptyGroups {
			st.warnCoded(fmt.Sprintf("group %q lost all members — dropped", tag),
				WarnGroupEmpty, map[string]string{"tag": tag})
		}
		if err != nil {
			st.warn(fmt.Sprintf("Xray JSON array body rejected: %v", err))
			break
		}
		// Неразобранные outbound'ы Xray-тела (неподдержанный протокол, битая
		// цепочка dialerProxy) встают на СВОИ места между принятыми узлами
		// (SPEC 116 W11). До этого они исчезали внутри ветки за WARN'ом в
		// логе, и на Xray-теле узлы kind=unsupported не рождались вовсе.
		flushJSON := newJSONRejectFlusher(st, xrayRejects)
		flushJSON(0)
		for i, node := range arrayNodes {
			if node != nil {
				if node.SourceTag == "" {
					node.SourceTag = node.Tag
				}
				// Синтезированные Xray-группы происхождения не имеют
				// (origin=null — warp-К1/группы); у обычных узлов источник —
				// перевод в форму sing-box, вид `singbox` (текст и есть
				// sing-box; хранение элемента Xray дословно — отдельная волна).
				originKind, originRaw := OriginKindSingbox, marshalNodeOriginJSON(node)
				if node.Scheme == configtypes.SchemeGroup {
					originKind, originRaw = "", ""
				}
				st.accept(node, originKind, originRaw)
			}
			// Сдача отбраковок идёт и для nil-элемента: позиции считались по
			// ИНДЕКСУ списка, и пропуск шага увёл бы запись за конец состава.
			flushJSON(i + 1)
		}

	default: // URI-список
		for _, line := range strings.Split(contentStr, "\n") {
			line = NormalizeSubscriptionTextLine(line)
			if line == "" {
				continue
			}
			// `#`-строка — КОММЕНТАРИЙ тела, а не запись состава: заголовки
			// подписки (`# profile-title:`, `# profile-update-interval:`) уже
			// вычитаны в SubMeta (ParseInlineComments), прочие — просто текст
			// автора списка. Показывать их ещё и строками состава значило бы
			// разобрать одно и то же дважды и объявить ошибкой то, что мы уже
			// успешно поняли (обкатка заход 3: «8 node error(s)» на пяти
			// заголовках и дате).
			if strings.HasPrefix(line, "#") {
				continue
			}
			// Анонс провайдера («Лучшие сервера», «ПОДХОДЯТ ДЛЯ ИГР») — тоже
			// запись состава, но узлом она не притворялась (SPEC 116 W13):
			// разбирать её незачем, а причина у неё своя, не «unsupported
			// scheme». Тегом станет сама подпись — так один и тот же баннер
			// матчится при повторном fetch и не плодит копий.
			if isProviderBannerLine(line) {
				st.warn(fmt.Sprintf("record rejected: %s", RejectReasonProviderBanner))
				st.reject(RejectReasonProviderBanner, OriginKindURI, line)
				continue
			}
			// Служебная запись маршрутизации — схему она заявила, но узлом
			// не является (см. RejectReasonServiceRecord). Проверяется ПОСЛЕ
			// баннера и ДО ParseNode: разбирать её незачем, а ошибкой
			// объявлять нельзя — код у неё info.
			if isServiceSchemeLine(line) {
				st.warn(fmt.Sprintf("record rejected: %s", RejectReasonServiceRecord))
				st.rejectCoded(RejectReasonServiceRecord, WarnServiceRecordIgnored, OriginKindURI, line)
				continue
			}
			// Кап проверяется ПОСЛЕ отсечек комментария и баннера: он
			// считает ЗАПИСИ состава, а ни `#`-строка, ни анонс провайдера
			// записью не являются. Стоя выше, он засчитывал каждый заголовок
			// и каждый баннер после капа в «beyond the cap», и пользователь
			// читал, что подписка обрезала на десятки узлов больше, чем
			// узлов в теле вообще есть.
			if st.capReached() {
				continue
			}
			// Строка `vpn://` в списке — тот же контейнер, что и тело из одной
			// этой ссылки (контракт 1.1.80): ВСЕ WG/AWG-контейнеры профиля,
			// origin каждого узла — самодостаточный текст `.conf` (wg_ini), а
			// не сама ссылка. Одиночный ParseNode отдал бы один контейнер из
			// нескольких с origin uri, и остальные локации терялись бы.
			if isAmneziaVPNLink(line) {
				st.acceptVPNLinkLine(line, skip)
				continue
			}
			// Обычный `http(s)://` с портом или логином — прокси; узел и его
			// исходник — ссылка схемой прокси.
			if link, ok := BareProxyLink(line); ok {
				line = link
			}
			node, err := ParseNode(line, skip)
			if err != nil {
				// Битая запись — деградация записи с warning, не подписки.
				// SPEC 116 W11: и не молчаливая пропажа — запись остаётся в
				// составе узлом kind=unsupported со своим исходником.
				//
				// Машинный код отказа (D-088) ставит тот, кто отказал, и он
				// едет в цепочке ошибки (rejectCodeOf): схему не ведёт ни
				// одна секция — `scheme_unsupported` (ParseNode оборачивает
				// ErrUnsupportedScheme); секция схему опознала, но формы
				// текст не прочитали — `form_unrecognized`. По тексту ошибки
				// код здесь не выдумывается: текст у каждой стороны свой.
				st.warnRejected(err)
				st.rejectCoded(err.Error(), rejectCodeOf(err), OriginKindURI, line)
				continue
			}
			if node == nil {
				continue // отсечено skip-фильтром
			}
			// Баннер, притворившийся ссылкой: разобрался безупречно, но ведёт
			// на цель, которая сервером не бывает. Проверяется ЗДЕСЬ, после
			// разбора, потому что признак — прочитанный адрес, а не вид
			// строки (см. isProviderBannerNode).
			if isProviderBannerNode(node) {
				// Сообщение провайдера приписывается к ТЕКСТУ причины:
				// параметра у записи отбраковки нет (RejectedBodyRecord
				// несёт код и текст, но не карту params), а выбросить
				// ремарку нельзя — она единственное содержимое баннера.
				// Материализация кода подставит {message} из этого же текста.
				reason := RejectReasonProviderBannerLink
				if msg := providerBannerMessage(node, line); msg != "" {
					reason = reason + ": " + msg
				}
				st.warn(fmt.Sprintf("record rejected: %s", reason))
				st.rejectCoded(reason, WarnProviderBannerLink, OriginKindURI, line)
				continue
			}
			st.accept(node, OriginKindURI, line)
		}
	}

	st.finish()
	return res, nil
}

// acceptVPNLinkLine — строка `vpn://` URI-списка: все контейнеры профиля
// принимаются по одному узлу с origin wg_ini, как у тела-ссылки. Профиль,
// который не распаковался вовсе, — отбраковка ЗАПИСИ на её позиции с
// исходником-строкой (SPEC 116 W11), как у любой битой строки списка.
func (st *bodyParseState) acceptVPNLinkLine(line string, skip []map[string]string) {
	nodes, origins, skipped, err := parseAmneziaVPNLinkWithOrigins(line, skip)
	if err != nil {
		st.warnRejected(err)
		st.rejectCoded(err.Error(), rejectCodeOf(err), OriginKindURI, line)
		return
	}
	if skipped > 0 {
		st.warn(fmt.Sprintf("vpn:// line: %d container(s) skipped", skipped))
	}
	for i, node := range nodes {
		st.accept(node, OriginKindWGIni, origins[i])
	}
}

// bodyParseState — счётчики одного разбора: кап, дедуп, уникализация.
type bodyParseState struct {
	res      *ParsedBody
	capN     int
	accepted int
	skipped  int // отброшено капом
	idCounts map[string]int
	dedup    *sourceDedup
}

func (st *bodyParseState) warn(msg string) {
	st.res.Warnings = append(st.res.Warnings, msg)
}

// warnCoded — то же предупреждение уровня тела с машинным кодом.
func (st *bodyParseState) warnCoded(msg, code string, params map[string]string) {
	st.res.WarningCodes = append(st.res.WarningCodes, BodyWarningCode{
		Index:  len(st.res.Warnings),
		Code:   code,
		Params: params,
	})
	st.warn(msg)
}

// warnRejected — предупреждение об отклонённой записи: текст парсера и код
// отказа с параметрами, если отказ его несёт. По коду причину переводит показ;
// другого пути к ней нет, когда тело не дало ни одного узла: такой ответ
// недостоверен, и отклонённая запись в состав не ложится.
func (st *bodyParseState) warnRejected(err error) {
	msg := fmt.Sprintf("record rejected: %v", err)
	var rej *linkmap.RejectError
	if errors.As(err, &rej) {
		st.warnCoded(msg, rej.Code, rej.Params)
		return
	}
	if protocol, ok := xrayUnsupportedProtocol(err); ok {
		st.warnCoded(msg, WarnProtocolUnsupported, map[string]string{"scheme": protocol})
		return
	}
	st.warn(msg)
}

// BodyWarningCode — код предупреждения уровня тела подписки: Index — номер
// строки в ParsedBody.Warnings, к которой код относится.
type BodyWarningCode struct {
	Index  int
	Code   string
	Params map[string]string
}

// reject запоминает неразобранную запись на её позиции (SPEC 116 W11).
//
// Счётчик принятых НЕ трогается: отбракованная запись не занимает ни номер
// {$num}, ни слот уникализации, ни место в капе — ровно как раньше, когда она
// просто исчезала. Запись без исходника не запоминается: показать было бы
// нечего, а «unsupported без origin» — форма, которую модель не держит.
func (st *bodyParseState) reject(reason, originKind, originRaw string) {
	st.rejectCoded(reason, "", originKind, originRaw)
}

// rejectCoded — та же отбраковка с машинным кодом причины (D-088).
//
// Отдельный метод, а не пятый параметр у reject: код сегодня назначен ровно
// одному пути (недостижимый dialerProxy), а reject зовут пять раз — добавлять
// всем пустую строку значило бы шуметь в местах, которых правка не касается.
func (st *bodyParseState) rejectCoded(reason, code, originKind, originRaw string) {
	if strings.TrimSpace(originRaw) == "" {
		return
	}
	st.res.Rejected = append(st.res.Rejected, RejectedBodyRecord{
		After:      st.accepted,
		Reason:     reason,
		Code:       code,
		OriginKind: originKind,
		OriginRaw:  originRaw,
	})
}

func (st *bodyParseState) capReached() bool {
	if st.accepted >= st.capN {
		st.skipped++
		return true
	}
	return false
}

// accept проводит запись через кап → дедуп → уникализацию сырого тега и
// кладёт её в результат. Порядок стадий обязателен (риск Р6): дедуп ДО
// тегов, иначе дубль получил бы уникализованный тег и собственную
// идентичность.
func (st *bodyParseState) accept(node *configtypes.ParsedNode, originKind, originRaw string) {
	if node == nil {
		return
	}
	if st.accepted >= st.capN {
		st.skipped++
		return
	}
	if !st.dedup.accept(node) {
		return
	}

	// ВХОД узла проставляется здесь, из того же origin.kind, который поедет в
	// state. Это не удобство, а инвариант: правила значений с `except_sources`
	// (потолок MTU у AmneziaWG) читают вход и на разборе, и на пересчёте кодов
	// при загрузке state, — и если бы вход брался из двух разных мест, узел
	// менял бы правила после перезапуска. Один источник, один перевод.
	if s := NodeSourceFromOriginKind(originKind); s != "" {
		node.Source = s
	}

	entry := &ParsedBodyEntry{
		Node:       node,
		OriginKind: originKind,
		OriginRaw:  originRaw,
	}
	if node.Scheme == configtypes.SchemeGroup {
		// Группы идентичности SPEC 112 не имеют, но сырой тег в контейнере
		// v7 обязан быть уникален среди ВСЕХ узлов — уникализируем той же
		// машиной; группа без тега не рождается (features/sources.md).
		//
		// Тег группе даётся НЕ здесь, а в finish(), после всех узлов
		// (IDENTITY.md §1.3, норма обеих сторон): иначе группа, стоящая в
		// теле раньше узла-тёзки, забирала бы `X`, и узел становился `X-2`.
		// На сыром теге узла держатся ссылки и отметки выключения, и
		// появление группы у провайдера не вправе их сдвигать.
		if strings.TrimSpace(node.Tag) == "" {
			st.warn("group without tag skipped")
			return
		}
		if t, ok := node.Outbound["type"].(string); ok {
			entry.GroupType = t
		}
	} else {
		entry.RawTag = StampNodeIdentity(node, st.idCounts)
		if entry.RawTag == "" {
			// Узел без тега: сырой тег — идентичность, без неё узлу не жить
			// в nodes[] (merge-ключа нет). Деградация записи.
			reason := fmt.Sprintf("record without tag (%s://%s)", node.Scheme, node.Server)
			st.warn(reason + " skipped")
			st.reject(reason, originKind, originRaw)
			return
		}
		// Хопы провайдера (`node.Chain`) здесь НЕ теряются и предупреждения
		// не требуют: материализация выделяет их служебными узлами и связывает
		// с владельцем полем Detour (relay_materialize.go, SPEC 120). Прежний
		// warning «materialized without them (W4)» стоял заглушкой, пока
		// переноса не было, и после его появления стал ложной тревогой —
		// пользователь видел предупреждение о потере там, где ничего не
		// терялось.
	}

	st.accepted++
	entry.Num = st.accepted
	st.res.Entries = append(st.res.Entries, entry)
}

// finish дорезолвливает группы (члены → сырые теги выживших) и ставит
// Truncated. Группа, потерявшая всех членов, выбрасывается: пустой urltest
// роняет старт ядра.
func (st *bodyParseState) finish() {
	if st.skipped > 0 {
		st.res.Truncated = true
		st.warnCoded(fmt.Sprintf("body truncated: %d record(s) beyond the cap of %d", st.skipped, st.capN),
			WarnMaxNodesExceeded, map[string]string{
				"limit":   strconv.Itoa(st.capN),
				"skipped": strconv.Itoa(st.skipped),
			})
	}

	// Сырые теги групп — ПОСЛЕ всех узлов, тем же счётчиком и в порядке тела
	// (IDENTITY.md §1.3): группа-тёзка узла получает `X-2` независимо от
	// позиции. До резолва состава: члены сопоставляются уже по итоговым тегам.
	for _, e := range st.res.Entries {
		if e.Node != nil && e.Node.Scheme == configtypes.SchemeGroup && e.RawTag == "" {
			e.RawTag = makeIdentityUnique(strings.TrimSpace(e.Node.Tag), st.idCounts)
		}
	}

	// Исходный тег (SourceTag) → сырой тег принятой записи. Узлы — первыми,
	// по той же норме, что у тегов: член `X` называет узел `X`, а не
	// группу-тёзку, стоящую в теле раньше него.
	rawByOriginal := make(map[string]string, len(st.res.Entries))
	for _, groups := range []bool{false, true} {
		for _, e := range st.res.Entries {
			if e.Node == nil || (e.Node.Scheme == configtypes.SchemeGroup) != groups {
				continue
			}
			orig := e.Node.SourceTag
			if orig == "" {
				orig = strings.TrimSpace(e.Node.Tag)
			}
			if orig == "" {
				continue
			}
			if _, taken := rawByOriginal[orig]; !taken {
				rawByOriginal[orig] = e.RawTag
			}
		}
	}
	collapsed := st.dedup.collapsedTags()
	resolveMember := func(memberTag string) (string, bool) {
		if raw, ok := rawByOriginal[memberTag]; ok {
			return raw, true
		}
		if survivor, ok := collapsed[memberTag]; ok {
			if raw, ok := rawByOriginal[survivor]; ok {
				return raw, true
			}
		}
		return "", false
	}

	kept := st.res.Entries[:0]
	for _, e := range st.res.Entries {
		if e.Node == nil || e.Node.Scheme != configtypes.SchemeGroup {
			kept = append(kept, e)
			continue
		}
		members := make([]string, 0)
		seen := make(map[string]struct{})
		var lost []string
		if rawMembers, ok := e.Node.Outbound[configtypes.GroupMembersKey].([]interface{}); ok {
			for _, item := range rawMembers {
				memberTag, ok := item.(string)
				if !ok {
					continue
				}
				raw, found := resolveMember(memberTag)
				if !found {
					// Вложенная группа-член или потерянный узел — потеря с
					// warning, не молча (SPEC Т3); одна запись на группу ниже.
					lost = append(lost, memberTag)
					continue
				}
				if _, dup := seen[raw]; dup {
					continue
				}
				seen[raw] = struct{}{}
				members = append(members, raw)
			}
		}
		if len(lost) > 0 && len(members) > 0 {
			// Группа живёт без части членов: код — на самом узле-группе
			// (warnings у kind=auto, контракт 1.1.66), в сводку источника
			// уходит только текст с именами потерянных — второй записи с
			// тем же кодом там нет.
			st.warn(fmt.Sprintf("group %q: %d member(s) not resolvable — dropped (%s)",
				e.RawTag, len(lost), strings.Join(lost, ", ")))
			markGroupMemberMissing(e.Node, len(lost))
		}
		if len(members) == 0 {
			st.warnCoded(fmt.Sprintf("group %q lost all members — dropped", e.RawTag),
				WarnGroupEmpty, map[string]string{"tag": e.RawTag})
			// Не молчаливая пропажа: группа с исходником встаёт в состав
			// отбраковкой с кодом на своём месте среди выживших (контракт
			// 1.1.49 — у каждой отбраковки код). Синтезированная группа
			// Xray исходника не имеет, и rejectCoded её не запомнит.
			if strings.TrimSpace(e.OriginRaw) != "" {
				st.res.Rejected = append(st.res.Rejected, RejectedBodyRecord{
					After:      len(kept),
					Reason:     fmt.Sprintf("group %q rejected: no resolvable members", e.RawTag),
					Code:       WarnGroupEmpty,
					OriginKind: e.OriginKind,
					OriginRaw:  e.OriginRaw,
				})
			}
			continue
		}
		e.MemberRawTags = members
		if def, ok := e.Node.Outbound["default"].(string); ok && def != "" {
			if raw, found := resolveMember(def); found {
				e.GroupDefaultRaw = raw
			} else {
				st.warn(fmt.Sprintf("group %q: default %q not in members — dropped", e.RawTag, def))
			}
		}
		kept = append(kept, e)
	}
	st.res.Entries = kept

	st.dedup.markSurvivors()
	st.dedup.logSummary("(body)")
	debuglog.DebugLog("ParseSubscriptionBody: %d entr(ies), truncated=%v, %d warning(s)",
		len(st.res.Entries), st.res.Truncated, len(st.res.Warnings))
}

// ApplyLegacyTagMachine — СТАРАЯ тег-машина одним вызовом: политика
// prefix/postfix/mask с переменными → нормализация → глобальная
// уникализация.
//
// Экспортирована для миграции v6→v7 (шаги 4–5 строят индекс «финальный тег →
// (folderId, сырой тег)» по старой машине — только так строковые хопы и
// detour-ссылки резолвятся честно, PLAN §5). Эмиссионная тег-машина W4
// воспроизводит тот же порядок применения — на ней держится
// байт-эквивалентность эталонов.
func ApplyLegacyTagMachine(node *configtypes.ParsedNode, prefix, postfix, mask string, nodeNum int, tagCounts map[string]int) string {
	if node == nil {
		return ""
	}
	// Маска — упразднённая форма (SPEC 118 W5): читает её только миграция,
	// поэтому её ветка живёт здесь, а не в прод-машине тегов.
	var tag string
	if mask != "" {
		tag = replaceTagVariables(mask, node, nodeNum)
	} else {
		tag = applyTagPrefixPostfix(node, prefix, postfix, nodeNum)
	}
	tag = textnorm.NormalizeProxyDisplay(tag)
	return MakeTagUnique(tag, tagCounts, "Migration")
}

// marshalNodeOriginJSON — диагностическое происхождение записи JSON-тела:
// канонический маршал Outbound-карты (encoding/json сортирует ключи карт —
// стабильно между запусками). Не «сырое тело провайдера» — его пофрагментно
// не существует; этого достаточно для показа per-node raw в Overview.
func marshalNodeOriginJSON(node *configtypes.ParsedNode) string {
	if node == nil || node.Outbound == nil {
		return ""
	}
	b, err := json.Marshal(node.Outbound)
	if err != nil {
		return ""
	}
	return string(b)
}
