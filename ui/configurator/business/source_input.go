// File source_input.go — ОБЩЕЕ ЯДРО разбора вставленного текста в узлы
// (SPEC 116 этап 3, W6; дыра Д6).
//
// # Зачем вынесено
//
// До W6 разбор текста жил внутри `AppendURLsToSources` и умел ровно одно:
// класть каждый разобранный узел ОТДЕЛЬНЫМ Source в корень `model.Sources`.
// Наполнение папки (цель 2) хочет тот же текст, тот же классификатор и ту же
// материализацию, но с другим адресом назначения — `Source.Nodes` папки.
//
// Второй разбор здесь запрещён прямым правилом кампании («эмиттер и парсер
// ходят парой»): две реализации одного разбора разъезжаются на первой же
// правке — ровно так уже терялись схемы masque/anytls/ssh. Поэтому текст
// превращается в узлы РОВНО ОДИН раз, здесь, а «куда положить» решает
// вызывающий: корень (`AppendURLsToSources`) или папка
// (`AppendNodesToFolder`).
//
// # Что ядро НЕ делает
//
// Оно не трогает модель, не поднимает ревизию и не уникализирует теги: тег
// уникализируется в пределах КОНТЕЙНЕРА, а контейнер ядру неизвестен (у корня
// одно пространство имён, у каждой папки своё). Это делает вызывающий —
// корневая ветка своей дедупой по URI, папка через `ServerNames`.
package business

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/linkmap"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/usererr"
)

// parsedSourceInput — результат разбора одного вставленного текста.
//
// Подписки и узлы разделены намеренно: подписка — это КОНТЕЙНЕР со своим
// URL и расписанием, узлом она не становится ни при каких условиях. Папка
// вложенных контейнеров не держит (features/sources.md: вложенных папок нет),
// поэтому её ветка на непустой `Subscriptions` обязана сказать об этом вслух,
// а не проглотить строку молча.
type parsedSourceInput struct {
	// Subscriptions — строки, распознанные как подписочные URL.
	Subscriptions []string
	// Nodes — материализованные узлы (server): share-URI, wg-INI и sing-box
	// JSON уже разобраны, тело лежит в Body, происхождение — в Origin.
	// Сырые теги НЕ уникализированы (см. шапку файла).
	Nodes []corestate.Node
	// URIOf[i] — исходный share-URI узла Nodes[i], либо "" для JSON-узла.
	// Нужен корневой ветке для дедупа по URI; папке — нет (там дедуп по тегу).
	URIOf []string
	// Unnamed[i] — у узла Nodes[i] не было собственного имени (ни #fragment,
	// ни tag в JSON), и тег ему выдан заглушкой. Такому узлу вызывающий
	// вправе дать имя извне — например, из имени импортируемого файла
	// (features/sources.md §«Наполнение папки» п.1).
	Unnamed []bool
	// DetourOf[i] — тег (во вставке) узла, через который звонит Nodes[i]
	// (SPEC 206: цель detour вставленного sing-box документа); "" — напрямую.
	// Короче Nodes, если хвост — не JSON-узлы. Вызывающий ставит Detour
	// ПОСЛЕ уникализации тегов: см. pastedDetours.
	DetourOf []string
	// HandshakeOf[i] — то же для handshake_detour, той же длины.
	HandshakeOf []string
	// Containers — папки и подписки, вставленные ЗАПИСЬЮ ХРАНЕНИЯ
	// (source_record_paste.go): «Copy JSON» строки источника отдаёт запись
	// целиком, и она возвращается сюда контейнером, а не узлом. Куда её
	// положить, решает вызывающий: корень — новым источником, папка —
	// узлами (вложенных папок нет).
	Containers []corestate.Source
	// Skipped — что из ввода не легло, с причинами.
	Skipped []SkippedInput
}

// parseSourceInput — текст → узлы. Единственный разбор на все пути Add.
//
// Порядок веток дословно повторяет прежний `AppendURLsToSources`: sing-box
// JSON выкусывается ДО построчного классификатора (документ многострочный, и
// цикл по строкам не нашёл бы в нём ни одной ссылки), и только «не JSON»
// уходит в классификатор строк.
//
// `fallbackIndex` — база нумерации заглушечных тегов (`server-N`): у корня она
// исторически считается от длины `model.Sources`, у папки — от длины её
// `Nodes`. Само правило «безымянному узлу выдаётся server-N» общее, поэтому
// живёт здесь, а не дублируется в двух вызывающих.
func parseSourceInput(input string, fallbackIndex int) (*parsedSourceInput, error) {
	if input == "" {
		return nil, usererr.Userf("input is empty")
	}

	// Несколько обычных `http(s)://`, и все — прокси: сразу серверы. Одиночный
	// адрес — сначала подписка.
	if list, ok := subscription.BareProxyList(input); ok {
		input = list
	}

	res := &parsedSourceInput{}
	next := fallbackIndex

	// Отчёт из записей «Метка: значение» (контракт 1.1.211) — документ
	// целиком: построчный классификатор раскрошил бы его на строки.
	if recs, ok := subscription.LabelRecordInput(input); ok {
		return parseLabelRecordInput(recs, res, next)
	}

	// Профиль OpenVPN (SPEC 222): текст целиком — один узел. Отказ отдаётся
	// словами кода: человек должен узнать, чего в профиле не хватает.
	if subscription.IsProfileText(input) {
		mat, tag, named, perr := config.MaterializeProfileNode(input)
		if perr != nil {
			return nil, errors.New(subscription.RejectText(perr, locale.GetLang()))
		}
		res.Nodes = append(res.Nodes, corestate.Node{
			Kind:     corestate.SourceKindServer,
			Enabled:  true,
			Tag:      tag,
			Body:     mat.Body,
			Origin:   &corestate.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw},
			Warnings: mat.Warnings,
		})
		res.URIOf = append(res.URIOf, "")
		res.Unnamed = append(res.Unnamed, !named)
		return res, nil
	}

	// Запись хранения (kind: folder/server/…) — раньше sing-box JSON: у неё
	// нет `type`, и carveSingboxJSON отдал бы её построчному классификатору,
	// где ни одна строка не ссылка.
	records, isRecord, recErr := carveSourceRecords(input)
	if recErr != nil {
		return nil, recErr
	}
	if isRecord {
		splitPastedRecords(records, res, &next)
		if len(res.Nodes) == 0 && len(res.Containers) == 0 {
			return nil, usererr.Userf("no sources found in the pasted record")
		}
		return res, nil
	}

	// isJSON отделяет «не JSON» от «битый JSON»: второе обязано дойти до
	// пользователя ошибкой, а не общим «no valid URLs to add».
	jsonNodes, isJSON, jsonErr := carveSingboxJSON(input)
	if jsonErr != nil {
		return nil, jsonErr
	}

	var conns, rawOf []string
	var lineOf []int
	if !isJSON {
		c := classifyInput(input, silentTiming{})
		res.Subscriptions, conns, rawOf, lineOf, res.Skipped = c.subscriptions, c.connections, c.rawOf, c.lineOf, c.skipped
	}
	if len(res.Subscriptions) == 0 && len(conns) == 0 && len(jsonNodes) == 0 && (looksLikeJSON(input) || len(res.Skipped) == 0) {
		return nil, nothingToAdd(input)
	}
	// У единственной строки номер лишний.
	defer func() {
		if strings.Contains(strings.TrimSpace(input), "\n") {
			sort.SliceStable(res.Skipped, func(i, j int) bool { return res.Skipped[i].Line < res.Skipped[j].Line })
			return
		}
		for i := range res.Skipped {
			res.Skipped[i].Line = 0
		}
	}()

	for i, uri := range conns {
		// Строка `vpn://` — контейнер Amnezia: ВСЕ его WG/AWG-узлы, тем же
		// разбором, что у тела подписки из одной этой ссылки (контракт
		// 1.1.80), с origin wg_ini — текстом `.conf` контейнера. Дедупа по
		// URI у них нет (URIOf пуст): узлы одной ссылки иначе отбросили бы
		// друг друга как дубли.
		if subscription.IsAmneziaVPNLink(uri) {
			mats, vErr := config.MaterializeVPNLinkNodes(uri)
			if vErr != nil {
				debuglog.WarnLog("AddSources: vpn:// link not parsed: %v — nodes not added", vErr)
				res.Skipped = append(res.Skipped, SkippedInput{Line: lineOf[i], Scheme: linkScheme(uri), Err: vErr})
				continue
			}
			for _, m := range mats {
				tag := strings.TrimSpace(m.Tag)
				unnamed := tag == ""
				if unnamed {
					next++
					tag = fmt.Sprintf("server-%d", next)
				}
				res.Nodes = append(res.Nodes, corestate.Node{
					Kind:     corestate.SourceKindServer,
					Enabled:  true,
					Tag:      tag,
					Body:     m.Body,
					Origin:   &corestate.Origin{Kind: m.OriginKind, Raw: m.OriginRaw},
					Warnings: m.Warnings,
				})
				res.URIOf = append(res.URIOf, "")
				res.Unnamed = append(res.Unnamed, unnamed)
			}
			continue
		}
		// Фрагмент ссылки (#имя) — это тег outbound'а: именно под ним узел
		// уедет в config.json и на него сошлются правила.
		tag := extractURIFragment(uri)
		unnamed := tag == ""
		if unnamed {
			next++
			tag = fmt.Sprintf("server-%d", next)
		}
		// SPEC 118 Т2: тело материализуется СРАЗУ, тем же путём, что у
		// миграции и fetch. Узел без тела собирать не из чего.
		//
		// SPEC 119: материализуется ИСХОДНИК, а не выведенная из него ссылка.
		// У вставленного конфига wg-quick это блок [Interface]…[Peer] со
		// всеми комментариями; у обычной ссылки исходник — она сама.
		material := uri
		if i < len(rawOf) && rawOf[i] != "" {
			material = rawOf[i]
		}
		mat, matErr := config.MaterializeServerNode(material, nil)
		if matErr != nil {
			debuglog.WarnLog("AddSources: URI %q not parsed: %v — node not added", uri, matErr)
			res.Skipped = append(res.Skipped, SkippedInput{Line: lineOf[i], Scheme: linkScheme(uri), Err: matErr})
			continue
		}
		res.Nodes = append(res.Nodes, corestate.Node{
			Kind:     corestate.SourceKindServer,
			Enabled:  true,
			Tag:      tag,
			Body:     mat.Body,
			Origin:   &corestate.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw},
			Warnings: mat.Warnings,
		})
		// Блок `.conf` без комментария с именем получает меткой адрес сервера:
		// это подстановка, а не имя, и имя файла её заменяет.
		if material != uri && tag == confPeerAddress(mat.Body) {
			unnamed = true
		}
		res.URIOf = append(res.URIOf, uri)
		res.Unnamed = append(res.Unnamed, unnamed)
	}

	for _, jn := range jsonNodes {
		if jn.Err != nil {
			res.Skipped = append(res.Skipped, SkippedInput{Name: jn.Label, Err: jn.Err})
			continue
		}
		// Имя из JSON-узла — тег outbound'а: под ним узел знают правила и
		// фильтры Направлений.
		tag := jn.Label
		unnamed := tag == ""
		if unnamed {
			next++
			tag = fmt.Sprintf("server-%d", next)
		}
		mat := jn.Mat
		if mat == nil {
			var matErr error
			mat, matErr = config.MaterializeServerNode("", jn.ConfigJSON)
			if matErr != nil {
				debuglog.WarnLog("AddSources: JSON node %q not parsed: %v — node not added", tag, matErr)
				res.Skipped = append(res.Skipped, SkippedInput{Name: tag, Err: matErr})
				continue
			}
		}
		res.Nodes = append(res.Nodes, corestate.Node{
			Kind:     corestate.SourceKindServer,
			Enabled:  true,
			Tag:      tag,
			Body:     mat.Body,
			Origin:   &corestate.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw},
			Warnings: mat.Warnings,
		})
		res.URIOf = append(res.URIOf, "")
		res.Unnamed = append(res.Unnamed, unnamed)
		res.DetourOf = append(res.DetourOf, jn.Detour)
		res.HandshakeOf = append(res.HandshakeOf, jn.Handshake)
	}

	return res, nil
}

// confPeerAddress — адрес первого пира в теле узла; "" — пиров нет.
func confPeerAddress(body json.RawMessage) string {
	var b struct {
		Peers []struct {
			Address string `json:"address"`
		} `json:"peers"`
	}
	if json.Unmarshal(body, &b) != nil || len(b.Peers) == 0 {
		return ""
	}
	return b.Peers[0].Address
}

// silentTiming — заглушка тайминга для `classifyInputLines`.
//
// Классификатор просит интерфейс замера только ради debug-лога; ядро зовут и
// из путей, где своего таймера нет, и заводить его ради одной строки лога
// значило бы тащить `debuglog.StartTiming` в каждый вызов.
type silentTiming struct{}

func (silentTiming) LogTiming(string, time.Duration) {}

// pastedDetours ставит узлам вставки detour и handshake_detour на соседей по вставке (SPEC 206)
// по тегам, под которыми они легли. placed[i] — легший узел Nodes[i] или nil,
// если он не лёг (дубль); folderID — id папки ("" — корень).
func pastedDetours(parsed *parsedSourceInput, placed []*corestate.Node, folderID string) {
	final := make(map[string]string, len(placed))
	for i, n := range placed {
		if n != nil && i < len(parsed.DetourOf) {
			final[parsed.Nodes[i].Tag] = n.Tag
		}
	}
	for i, n := range placed {
		if n == nil || i >= len(parsed.DetourOf) {
			continue
		}
		if parsed.DetourOf[i] != "" {
			n.Detour = config.PastedDetourLink(parsed.DetourOf[i], final, folderID)
		}
		if parsed.HandshakeOf[i] != "" {
			n.HandshakeDetour = config.PastedDetourLink(parsed.HandshakeOf[i], final, folderID)
		}
	}
}

// labelRefusalText — отказ записи отчёта словами реестра на языке окна; кода в
// реестре нет — машинная строка.
func labelRefusalText(r linkmap.RecordLink) string {
	if reg, err := registry.Get(); err == nil {
		if _, t, ok := reg.WarningText(r.Code, locale.GetLang(), map[string]string{"field": r.Field}); ok && strings.TrimSpace(t) != "" {
			return t
		}
	}
	return subscription.LabelRecordRefusal(r)
}

// parseLabelRecordInput — узел на запись отчёта: тело из ссылки записи, она
// же происхождение; имя — подпись, которую ссылка несёт в контейнере;
// предупреждения записи — на узел. Ни одного узла — ошибка с причинами
// отказов: молча вернуть пустой результат значило бы спрятать, почему отчёт
// ничего не дал.
func parseLabelRecordInput(recs []linkmap.RecordLink, res *parsedSourceInput, next int) (*parsedSourceInput, error) {
	var refused []string
	for _, r := range recs {
		if r.Refused() {
			refused = append(refused, subscription.LabelRecordRefusal(r))
			res.Skipped = append(res.Skipped, SkippedInput{Err: errors.New(labelRefusalText(r))})
			continue
		}
		mat, err := config.MaterializeServerNode(r.Link, nil)
		if err != nil {
			refused = append(refused, locale.ErrText(err))
			res.Skipped = append(res.Skipped, SkippedInput{Err: err})
			continue
		}
		tag := ""
		if n, perr := subscription.ParseNode(r.Link, nil); perr == nil && n != nil {
			tag = strings.TrimSpace(n.Label)
		}
		unnamed := tag == ""
		if unnamed {
			next++
			tag = fmt.Sprintf("server-%d", next)
		}
		warnings := mat.Warnings
		for _, w := range r.Warnings {
			warnings = append(warnings, corestate.NodeWarning{Code: w.Code, Params: w.Params})
		}
		res.Nodes = append(res.Nodes, corestate.Node{
			Kind:     corestate.SourceKindServer,
			Enabled:  true,
			Tag:      tag,
			Body:     mat.Body,
			Origin:   &corestate.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw},
			Warnings: warnings,
		})
		res.URIOf = append(res.URIOf, r.Link)
		res.Unnamed = append(res.Unnamed, unnamed)
	}
	if len(refused) > 0 {
		debuglog.WarnLog("AddSources: report records skipped: %s", strings.Join(refused, "; "))
	}
	if len(res.Nodes) == 0 {
		// Пользователю — текст кода отказа из реестра на языке UI (у
		// `adguard_not_connected` он и говорит, что делать); кода в реестре
		// нет — машинная строка, как в журнале.
		var texts []string
		for _, r := range recs {
			if !r.Refused() {
				continue
			}
			text := labelRefusalText(r)
			if !containsText(texts, text) {
				texts = append(texts, text)
			}
		}
		if len(texts) == 0 {
			texts = refused
		}
		return nil, errors.New(strings.Join(texts, "\n"))
	}
	return res, nil
}

func containsText(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
