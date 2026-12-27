// File migrate_materialize.go — материализация узлов для миграции v6 → v7
// (SPEC 118 W2, PLAN §5 шаг 1).
//
// Реализация хуков state.MigrationHooks: единственный легальный потребитель
// старого raw-кэша вне fetch-пути. Тело подписки гонится через НОВЫЙ чистый
// парсер (subscription.ParseSubscriptionBody — skip/дедуп/уникализация/кап),
// поэтому body мигрированных узлов и body свежего fetch W3 — один код:
// иначе первый fetch после апгрейда дал бы массовый «body изменился».
//
// Живёт в пакете config, а не state: эмиттеры outbound-JSON и парсер
// подписок сами импортируют state — прямой вызов из state дал бы цикл
// импорта (тот же приём, что subscription.NodeIdentityFunc, node_hash.go).
package config

import (
	"encoding/json"
	"fmt"
	"strings"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/jsonfmt"
	"singbox-launcher/internal/usererr"
)

// init подставляет реализацию в state: пакет config импортируется каждым
// путём, который зовёт state.Load (core, UI, debugapi), поэтому к моменту
// первой миграции хуки уже стоят. Тесты пакета state в изоляции работают с
// nil-хуком — миграция честно предупреждает вместо материализации.
func init() {
	state.SetMigrationHooks(state.MigrationHooks{
		MaterializeSubscription: materializeSubscriptionForMigration,
		MaterializeServer:       materializeServerForMigration,
		SanitizeBody:            sanitizeStoredNodeBody,
		ClassifyOriginKind: func(raw string) string {
			kind, _ := subscription.ClassifyOriginText(raw)
			return kind
		},
	})
}

// materializeSubscriptionForMigration — raw-тело подписки → канонические
// узлы v7 + финальные теги старой тег-машины + legacy-хэши.
func materializeSubscriptionForMigration(req state.MigrationSubRequest) (*state.MigrationSubResult, error) {
	body := req.Body
	// Raw-файл хранит недекодированное тело (как пришло по сети) — fetch
	// отдаёт парсеру уже декодированное; мимикрируем тот же контракт
	// (см. core/rebuild_raw_cache.go buildBodyLookup).
	if dec, err := subscription.DecodeSubscriptionContent(body); err == nil {
		body = dec
	}

	pb, err := subscription.ParseSubscriptionBody(body, req.Skip, req.MaxNodes)
	if pb == nil {
		return nil, err
	}
	res := &state.MigrationSubResult{
		Truncated: pb.Truncated,
		Warnings:  append([]string(nil), pb.Warnings...),
	}
	if err != nil {
		res.Warnings = append(res.Warnings, err.Error())
	}

	// Счётчик идентичности контейнера — ТОТ ЖЕ, что у fetch
	// (MaterializeSubscriptionBody): теги релеев выводятся из тега владельца
	// и обязаны разводиться с настоящими именами тела одной машиной. Здесь он
	// собирается из принятых записей и отбракованных — миграция узлов
	// kind=unsupported не рождает, но их имена в контейнере всё равно заняты.
	idCounts := make(map[string]int, len(pb.Entries))
	for _, e := range pb.Entries {
		if e != nil {
			idCounts[e.RawTag] = 1
		}
	}
	for _, r := range pb.Rejected {
		if tag := nameFromRejectedRecord(r); tag != "" {
			idCounts[tag] = 1
		}
	}

	for _, e := range pb.Entries {
		if e == nil || e.Node == nil {
			continue
		}
		// Финальный тег считается ДО правок узла и без записи в node.Tag:
		// {$tag} в политике читает сырой провайдерский тег.
		finalTag := subscription.ApplyLegacyTagMachine(e.Node, req.TagPrefix, req.TagPostfix, req.TagMask, e.Num, req.TagCounts)

		node, convErr := canonicalNodeFromEntry(req.SubID, e)
		if convErr != nil {
			// Битая запись — деградация записи, не подписки (SPEC Т3):
			// старый движок такой узел тоже не доносил до конфига.
			res.Warnings = append(res.Warnings, fmt.Sprintf("node %q not emittable — dropped: %v", e.RawTag, convErr))
			continue
		}
		// Служебные узлы записи (релеи BYPASS) — ВСЕГДА отдельными узлами,
		// ровно как на fetch-пути. Не делай миграция этого, первый же fetch
		// после апгрейда добавил бы релеи как «новые узлы», а до него
		// BYPASS-подписка шла бы напрямую, то есть в блокировку.
		relays, detour := relayNodesFromEntry(req.SubID, e, node.Tag, idCounts)
		if detour != nil {
			node.Detour = detour
		}
		mat := state.MigrationMaterializedNode{Node: node, FinalTag: finalTag}
		if node.Kind == state.SourceKindServer {
			mat.LegacyHash = LegacyNodeIdentityHash(e.Node)
		}
		res.Nodes = append(res.Nodes, mat)
		for _, relay := range relays {
			// Финальный тег релея — ЕГО СОБСТВЕННЫЙ: в старой тег-машине
			// служебных узлов не существовало вовсе, поэтому ни правило,
			// ни хоп, ни отметка выключения на них не ссылаются, и
			// переписывать под старое имя нечего. LegacyHash по той же
			// причине пуст: legacy-ключа у релея никогда не было.
			res.Nodes = append(res.Nodes, state.MigrationMaterializedNode{
				Node:     relay,
				FinalTag: relay.Tag,
			})
		}
	}
	return res, nil
}

// stateWarnings — записи деградаций разбора в форме состояния.
//
// Пара конвертеров живёт здесь, а не в state: направление импорта
// config → state, и обратной зависимости у state быть не может (иначе цикл).
// Форма у типов одна (PARSING_PRINCIPLES §6) — конверсия механическая. Обратный
// конвертер (state → configtypes) заводится волной W2c вместе со своим
// вызывающим: пустой, он немедленно уехал бы в `unused`.
func stateWarnings(in []configtypes.Warning) []state.NodeWarning {
	if len(in) == 0 {
		return nil
	}
	out := make([]state.NodeWarning, 0, len(in))
	for _, w := range in {
		out = append(out, state.NodeWarning{
			Code:   w.Code,
			Path:   w.Path,
			Value:  w.Value,
			Params: copyWarningParams(w.Params),
			// Признак «не применено» (контракт 1.1.87) едет в state как
			// есть: его видят карточка узла и Debug API.
			Applied: w.Applied,
		})
	}
	return out
}

// copyWarningParams — копия карты подстановок (общая карта у двух записей
// означала бы правку одной через другую).
func copyWarningParams(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// canonicalNodeFromEntry — общая конверсия принятой записи тела в
// канонический узел v7 (server с body/origin либо auto с group).
//
// Один код на миграцию W2 и fetch W3 намеренно: body мигрированных узлов и
// body свежего fetch обязаны совпадать байт-в-байт — иначе первый fetch
// после апгрейда дал бы массовый «body изменился».
func canonicalNodeFromEntry(subID string, e *subscription.ParsedBodyEntry) (state.Node, error) {
	var origin *state.Origin
	if e.OriginKind != "" {
		origin = &state.Origin{Kind: e.OriginKind, Raw: e.OriginRaw}
	}

	if e.Node.Scheme == configtypes.SchemeGroup {
		group := &state.AutoGroup{
			GroupType: e.GroupType,
			Members:   make([]state.NodeLink, 0, len(e.MemberRawTags)),
			Strategy:  autoStrategyFromGroupOptions(e.Node.Outbound),
		}
		for _, raw := range e.MemberRawTags {
			// Члены резолвятся на узлы ТОЙ ЖЕ подписки по сырым тегам —
			// контейнер и есть связь (features/sources.md «Auto»).
			// Вид члена пишется сразу (контракт 1.1.191): провайдерская группа
			// называет узлы своей подписки.
			group.Members = append(group.Members, state.NodeLink{Type: configtypes.LinkTypeNode, FolderID: subID, Tag: raw})
		}
		// default только у selector; urltest со stray default не плодим.
		// Умолчание — сразу парой, как члены: оно называет член той же
		// подписки (NODE_LINK.md §4.1).
		if group.GroupType == state.AutoGroupSelector && e.GroupDefaultRaw != "" {
			group.Default = &state.NodeLink{FolderID: subID, Tag: e.GroupDefaultRaw}
		}
		return state.Node{
			Kind:    state.SourceKindAuto,
			Tag:     e.RawTag,
			Enabled: true,
			Origin:  origin,
			Group:   group,
			// Коды разбора группы (group_member_missing — часть членов не
			// доехала) едут с узлом, как у server: warnings у kind=auto
			// разрешены с контракта 1.1.66.
			Warnings: stateWarnings(e.Node.Warnings),
		}, nil
	}

	bodyJSON, warns, drop := materializeParsedNodeBody(e.Node)
	if drop != nil {
		return state.Node{}, dropErr(drop)
	}
	return state.Node{
		Kind:    state.SourceKindServer,
		Tag:     e.RawTag,
		Enabled: true,
		Origin:  origin,
		Body:    bodyJSON,
		// Коды разбора едут с узлом (SPEC 131 W2b, шов Л1): до этого они
		// доживали до записи и молча терялись здесь. SubUpdateStatus.Warnings
		// не трогаем — это сводка по ИСТОЧНИКУ, другая сущность (Л15).
		// Набор — парсерные коды плюс санитайзерные, в этом порядке (W2c).
		Warnings: stateWarnings(warns),
	}, nil
}

// materializeServerForMigration — body корневого server-источника из URI
// либо ручного config_json (приоритет за config_json — как у старого
// парсера: раз пользователь сохранил ручной JSON, URI намеренно
// игнорируется).
func materializeServerForMigration(req state.MigrationServerRequest) (*state.MigrationServerResult, error) {
	// JSON в поле происхождения — не ссылка: текст, который правили руками в
	// поле Origin (или принесли в `uri` legacy-бэкапа), читается по своей
	// ФОРМЕ, а не по тому, под каким видом его записали. Иначе объект
	// уходил в разбор ссылки и падал на «not a link: no scheme» — так и
	// ломался узел Tailscale с правленым происхождением.
	if len(req.ConfigJSON) == 0 && subscription.IsJSONOriginText(req.URI) {
		req.ConfigJSON = json.RawMessage(strings.TrimSpace(req.URI))
	}
	if len(req.ConfigJSON) > 0 {
		// Диалект решает реестр (контракт 1.1.165): Xray-текст идёт
		// разбором Xray, sing-box — ручным телом. Ручной объект идёт ТЕМ ЖЕ
		// конвейером, что и ссылка (ловушка Л2): до W2c он ехал в тело
		// дословно через stripTagAndDetour, и вставленный мусор валил
		// `sing-box check` на ВСЁМ конфиге. `tag` и `detour` снимает сам
		// санитайзер — они managed-ключи сборки. Источником остаётся ВЕСЬ
		// текст (документ — документом, §11 п.2), а не тело первого узла.
		node, kind, err := parsedNodeFromJSONSource(req.ConfigJSON)
		if err != nil {
			return nil, err
		}
		delete(node.Outbound, buildHandshakeDetourField) // как detour: ссылка записи, не тело
		body, warns, drop := materializeParsedNodeBody(node)
		if drop != nil {
			return nil, usererr.Userf("manual config_json: %s", dropErr(drop))
		}
		return &state.MigrationServerResult{
			Body:       body,
			OriginKind: kind,
			OriginRaw:  string(req.ConfigJSON),
			LegacyHash: LegacyNodeIdentityHash(node),
			Warnings:   stateWarnings(warns),
		}, nil
	}

	// Блок wg-quick — не URI: его нельзя нормализовать построчно и скормить
	// ParseNode. Происхождением узла остаётся ИСХОДНЫЙ текст блока
	// (SPEC 119), поэтому конвертация в канонический wireguard:// здесь
	// промежуточная и в origin не попадает: иначе Regen переписал бы raw
	// нашим собственным выводом и потерял комментарии блока — ровно то, ради
	// чего исходник и хранится.
	// Профиль OpenVPN — тоже текст, а не ссылка (контракт 1.1.251).
	if subscription.IsProfileText(req.URI) {
		mat, _, err := materializeProfile(req.URI)
		return mat, err
	}
	if blocks := subscription.WGConfBlocksOf(req.URI); len(blocks) > 0 {
		return materializeWGConfBlock(blocks)
	}

	line := subscription.NormalizeSubscriptionTextLine(req.URI)
	if line == "" {
		return nil, usererr.Userf("no URI and no config_json")
	}
	// Контейнер Amnezia `vpn://` — источник, а не происхождение узла
	// (контракт 1.1.72/1.1.80): узел собирается из текста `.conf` контейнера,
	// и этот текст становится origin (wg_ini). Одиночный вход отдаёт ОДИН
	// узел — дефолтный контейнер; прочие называет код
	// amnezia_container_choice. Все контейнеры сразу даёт
	// MaterializeVPNLinkNodes — его зовёт вставка в форму источника.
	if subscription.IsAmneziaVPNLink(line) {
		mats, err := materializeVPNLink(line)
		if err != nil {
			return nil, err
		}
		first := mats[0]
		if len(mats) > 1 {
			first.warnings = append(first.warnings, state.NodeWarning{Code: subscription.WarnAmneziaContainerChoice})
		}
		return &state.MigrationServerResult{
			Body:       first.body,
			OriginKind: state.OriginKindWGIni,
			OriginRaw:  first.originRaw,
			LegacyHash: LegacyNodeIdentityHash(first.node),
			Warnings:   first.warnings,
		}, nil
	}
	node, err := subscription.ParseNode(line, nil)
	if err != nil {
		return nil, err
	}
	if node == nil {
		return nil, usererr.Userf("URI parsed to no node")
	}
	body, warns, drop := materializeParsedNodeBody(node)
	if drop != nil {
		return nil, dropErr(drop)
	}
	return &state.MigrationServerResult{
		Body:       body,
		OriginKind: state.OriginKindURI,
		OriginRaw:  req.URI, // байт в байт, как хранился
		LegacyHash: LegacyNodeIdentityHash(node),
		Warnings:   stateWarnings(warns),
	}, nil
}

// materializeWGConfBlock собирает узел из текста wg-quick.
//
// Ровно один блок: материализуется ОДИН узел, и текст, несущий несколько
// секций [Interface], для этого входа неоднозначен — из какого блока
// собирать. Пользователю это сообщается ошибкой, а не выбором наугад.
func materializeWGConfBlock(blocks []string) (*state.MigrationServerResult, error) {
	if len(blocks) > 1 {
		return nil, usererr.Userf("wg-quick text carries %d [Interface] blocks — one node needs exactly one", len(blocks))
	}
	raw := blocks[0]
	// Текст `.conf` ведёт СЕКЦИЯ реестра напрямую: промежуточная ссылка
	// `wireguard://` больше не строится (SPEC 133).
	node, err, known := subscription.ParseWGConfByEngine(raw, nil)
	if !known {
		return nil, usererr.Userf("wg-quick block: not recognized as a WireGuard config")
	}
	if err != nil {
		return nil, usererr.Userf("wg-quick block: %s", err)
	}
	if node == nil {
		return nil, usererr.Userf("wg-quick block parsed to no node")
	}
	body, warns, drop := materializeParsedNodeBody(node)
	if drop != nil {
		return nil, usererr.Userf("wg-quick block: %s", dropErr(drop))
	}
	return &state.MigrationServerResult{
		Body:       body,
		OriginKind: state.OriginKindWGIni,
		OriginRaw:  raw, // блок байт в байт, а не выведенный из него URI
		LegacyHash: LegacyNodeIdentityHash(node),
		Warnings:   stateWarnings(warns),
	}, nil
}

// materializeProfile собирает узел из текста профиля OpenVPN; вторым — сам
// узел разбора: его имя нужно тому, кто заводит запись.
func materializeProfile(text string) (*state.MigrationServerResult, *configtypes.ParsedNode, error) {
	node, err := subscription.ParseProfile(text, "", nil)
	if err != nil {
		return nil, nil, err
	}
	if node == nil {
		return nil, nil, usererr.Userf("OpenVPN profile parsed to no node")
	}
	body, warns, drop := materializeParsedNodeBody(node)
	if drop != nil {
		return nil, nil, usererr.Userf("OpenVPN profile: %s", dropErr(drop))
	}
	return &state.MigrationServerResult{
		Body:       body,
		OriginKind: state.OriginKindOvpn,
		OriginRaw:  text, // профиль байт в байт
		LegacyHash: LegacyNodeIdentityHash(node),
		Warnings:   stateWarnings(warns),
	}, node, nil
}

// MaterializeProfileNode — тело узла из профиля OpenVPN и его тег. named —
// имя дал сам профиль; иначе тег — адрес сервера, и вызывающий вправе взять
// имя файла.
func MaterializeProfileNode(text string) (mat *ServerNodeMaterial, tag string, named bool, err error) {
	res, node, err := materializeProfile(text)
	if err != nil {
		return nil, "", false, err
	}
	mat = &ServerNodeMaterial{Body: res.Body, OriginKind: res.OriginKind, OriginRaw: res.OriginRaw, Warnings: res.Warnings}
	return mat, node.Tag, subscription.ProfileNamed(node), nil
}

// stripTagAndDetour убирает из outbound-объекта ключи tag и detour,
// СОХРАНЯЯ порядок остальных (body_keyorder.go).
//
// Порядок обязателен (W4, риск Р1): тело — это ровно то, что эмиттер пишет в
// config.json без tag/detour, и сборка возвращает их на прежние места. Сортируй
// мы ключи здесь (как делал каркас W2), эмиссия из nodes[] расходилась бы со
// старым движком на КАЖДОМ узле, и байт-эквивалентность эталонов была бы
// недостижима в принципе.
func stripTagAndDetour(raw json.RawMessage) (json.RawMessage, error) {
	obj, err := decodeOrderedJSONObject(raw)
	if err != nil {
		return nil, err
	}
	obj.delete("tag")
	obj.delete("detour")
	return obj.encode(), nil
}

// autoStrategyFromGroupOptions — allowlist-перенос опций провайдерской
// группы в AutoStrategy (PLAN §3.1): url / interval / idle_timeout /
// tolerance / interrupt_exist_connections. Неизвестные и невыразимые ключи
// отбрасываются — форма настроек та же, что у Направления, и лишнему в ней
// места нет (тот же принцип, что state.autoFromLegacyGroup).
func autoStrategyFromGroupOptions(outbound map[string]interface{}) configtypes.DirectionAuto {
	var auto configtypes.DirectionAuto
	if outbound == nil {
		return auto
	}
	if s, ok := outbound["url"].(string); ok {
		auto.URL = s
	}
	if s, ok := outbound["interval"].(string); ok {
		auto.Interval = s
	}
	if s, ok := outbound["idle_timeout"].(string); ok {
		auto.IdleTimeout = s
	}
	switch t := outbound["tolerance"].(type) {
	case float64:
		auto.Tolerance = configtypes.NewTemplateInt(int(t))
	case int:
		auto.Tolerance = configtypes.NewTemplateInt(t)
	}
	if b, ok := outbound["interrupt_exist_connections"].(bool); ok {
		flag := b
		auto.InterruptExistConnections = &flag
	}
	return auto
}

// ServerNodeMaterial — тело узла-сервера и его происхождение.
type ServerNodeMaterial struct {
	// Body — готовый sing-box outbound, чист от tag/detour.
	Body json.RawMessage
	// OriginKind / OriginRaw — происхождение записи (state.OriginKind*).
	OriginKind string
	OriginRaw  string
	// Warnings — коды деградаций этого разбора (SPEC 131 W2b, Л1).
	//
	// Потребитель кладёт их в state.Node.Warnings ПОЛНЫМ ЗАМЕЩЕНИЕМ, а не
	// дописыванием (Л5): warnings — производная тела, и Regen из того же
	// origin.raw обязан дать ровно тот набор, что даёт первая материализация.
	// Дописывание оставило бы на узле коды правил, которые он давно перерос.
	//
	// Пусто у ветки ручного config_json: тот путь идёт мимо парсеров и
	// собственных кодов пока не имеет — его переводит W2c.
	Warnings []state.NodeWarning
}

// MaterializeServerNode — ЕДИНСТВЕННАЯ точка превращения «share-URI или
// ручной JSON» в тело узла v7 (SPEC 118 Т2).
//
// Одна и та же функция обслуживает миграцию, добавление источника в UI и
// «Regen from raw»: второй реализацией они разъехались бы на первой же
// правке эмиттера — ровно тот класс расхождений, из-за которого
// emitter-parser-pairing уже стоил трёх схем.
func MaterializeServerNode(uri string, configJSON json.RawMessage) (*ServerNodeMaterial, error) {
	return materializeServerNode(uri, configJSON, true)
}

// MaterializeEditedBody — тело из вкладки JSON у узла, чьё происхождение НЕ
// JSON (ссылка, INI): правка тела происхождение не меняет, и тело не
// авторское (контракт 1.1.87, PARSING_PRINCIPLES §10.1: вид источника не
// `singbox_outbound`) — правила реестра применяются как у обычного тела.
func MaterializeEditedBody(configJSON json.RawMessage) (*ServerNodeMaterial, error) {
	return materializeServerNode("", configJSON, false)
}

func materializeServerNode(uri string, configJSON json.RawMessage, authored bool) (*ServerNodeMaterial, error) {
	if len(configJSON) > 0 && !authored {
		node, kind, err := parsedNodeFromJSONSource(configJSON)
		if err != nil {
			return nil, err
		}
		node.Authored = false
		node.Source = configtypes.NodeSourceOther
		delete(node.Outbound, buildHandshakeDetourField) // как detour: ссылка записи, не тело
		body, warns, drop := materializeParsedNodeBody(node)
		if drop != nil {
			return nil, usererr.Userf("manual config_json: %s", dropErr(drop))
		}
		return &ServerNodeMaterial{Body: body, OriginKind: kind, OriginRaw: string(configJSON), Warnings: stateWarnings(warns)}, nil
	}
	res, err := materializeServerForMigration(state.MigrationServerRequest{URI: uri, ConfigJSON: configJSON})
	if err != nil {
		return nil, err
	}
	return &ServerNodeMaterial{
		Body:       res.Body,
		OriginKind: res.OriginKind,
		OriginRaw:  res.OriginRaw,
		Warnings:   res.Warnings,
	}, nil
}

// parsedNodeFromJSONSource — узел из JSON-текста источника по его диалекту
// (реестр видов источника, контракт 1.1.165): Xray — разбором Xray любой
// формы (NodeFromXrayJSON); sing-box — тело узла из документа, массива или
// объекта → ручное тело. Возвращает вид происхождения текста.
func parsedNodeFromJSONSource(raw json.RawMessage) (*configtypes.ParsedNode, string, error) {
	// Комментарии исходника (контракт 1.1.172) разбору не нужны: узел
	// собирается из текста без них, а origin.raw вызывающий хранит как набран.
	text := strings.TrimSpace(jsonfmt.StripComments(string(raw)))
	kind, sourceKind := subscription.ClassifyOriginText(text)
	if kind == state.OriginKindXray {
		node, err := subscription.NodeFromXrayJSON([]byte(text), sourceKind)
		if err != nil {
			return nil, "", usererr.Userf("xray source: %s", err)
		}
		return node, kind, nil
	}
	body, err := nodeBodyOfJSONOriginText([]byte(text))
	if err != nil {
		return nil, "", err
	}
	node, err := subscription.NodeFromManualConfigJSON(body)
	if err != nil {
		return nil, "", usererr.Userf("manual config_json: %s", err)
	}
	return node, state.OriginKindSingbox, nil
}

// nodeBodyOfJSONOriginText — тело узла из JSON-текста происхождения:
// документ узла → первый узел, массив тел → первый элемент, иначе сам
// объект. Об отброшенном остатке здесь не сообщается: это путь
// материализации, а не формы; форма предупреждает сама (jsonInputDropsRest).
func nodeBodyOfJSONOriginText(raw []byte) (json.RawMessage, error) {
	switch {
	case IsNodeDocument(raw):
		body, _, err := ParseNodeDocumentFirstNode(raw)
		return body, err
	case IsNodeBodyArray(raw):
		body, _, err := ParseNodeBodyArray(raw)
		return body, err
	}
	return json.RawMessage(raw), nil
}

// VPNLinkNodeMaterial — один узел профиля `vpn://`: тег (метка, которую узлу
// дал разбор — описание профиля и имя контейнера) и материал узла с origin
// wg_ini.
type VPNLinkNodeMaterial struct {
	Tag string
	ServerNodeMaterial
}

// MaterializeVPNLinkNodes — строка `vpn://` → ВСЕ WG/AWG-узлы профиля, тем
// же разбором, что у тела подписки из одной этой ссылки (контракт 1.1.80):
// тело каждого узла собрано из текста `.conf` контейнера с перенесёнными
// значениями контейнера (MTU, DNS профиля), и этот текст — его origin
// (wg_ini). Контейнер, из которого узел не собрался, пропускается (как в
// теле подписки); профиль без единого узла — ошибка.
func MaterializeVPNLinkNodes(link string) ([]VPNLinkNodeMaterial, error) {
	mats, err := materializeVPNLink(link)
	if err != nil {
		return nil, err
	}
	out := make([]VPNLinkNodeMaterial, 0, len(mats))
	for _, m := range mats {
		out = append(out, VPNLinkNodeMaterial{
			Tag: m.node.Tag,
			ServerNodeMaterial: ServerNodeMaterial{
				Body:       m.body,
				OriginKind: state.OriginKindWGIni,
				OriginRaw:  m.originRaw,
				Warnings:   m.warnings,
			},
		})
	}
	return out, nil
}

type vpnLinkMaterial struct {
	node      *configtypes.ParsedNode
	body      json.RawMessage
	originRaw string
	warnings  []state.NodeWarning
}

func materializeVPNLink(link string) ([]vpnLinkMaterial, error) {
	nodes, origins, _, err := subscription.ParseAmneziaVPNLinkWithOrigins(strings.TrimSpace(link), nil)
	if err != nil {
		return nil, err
	}
	out := make([]vpnLinkMaterial, 0, len(nodes))
	var lastDrop error
	for i, node := range nodes {
		body, warns, drop := materializeParsedNodeBody(node)
		if drop != nil {
			lastDrop = dropErr(drop)
			continue
		}
		out = append(out, vpnLinkMaterial{node: node, body: body, originRaw: origins[i], warnings: stateWarnings(warns)})
	}
	if len(out) == 0 {
		if lastDrop != nil {
			return nil, usererr.Userf("vpn:// profile: %s", lastDrop)
		}
		return nil, usererr.Userf("vpn:// profile yielded no nodes")
	}
	return out, nil
}
