// Package stateedit — правка состояния по образу Конфигуратора: добавить,
// изменить, включить, выключить и удалить одну запись (SPEC 160, SPEC 223).
//
// Операции работают со state.State, а не с моделью визарда: их зовёт Debug
// API, которому ui/* недоступен (цикл импортов), а правка состояния обязана
// вести себя так же, как одноимённая кнопка Конфигуратора. Разбор ввода,
// уникализация тегов и чистка ссылок здесь повторяют ветки UI
// (ui/configurator/business: parseSourceInput, AppendURLsToSources,
// AppendNodesToFolder, editRootNameRefs) поверх тех же
// core-функций разбора — второго разбора ссылок здесь нет.
//
// Пакет не сохраняет состояние и не пересобирает конфиг: загрузку, нормы
// записи, сохранение и пересборку делает вызывающий под своим мьютексом.
// Отказы — значения четырёх видов: *FieldError (семантика запроса, с полем),
// *AmbiguousError (селектор совпал с несколькими записями), *ConflictError
// (запись держит что-то другое) и ErrNotFound (цели нет; проверяется
// errors.Is).
package stateedit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// ErrNotFound — цели операции нет (узла, папки, правила, DNS-записи).
var ErrNotFound = errors.New("not found")

// FieldError — запрос разобран, но по смыслу неприменим: Field называет
// поле запроса, к которому относится отказ.
type FieldError struct {
	Field string
	Msg   string
}

func (e *FieldError) Error() string { return e.Msg }

func fieldErr(field, format string, args ...interface{}) error {
	return &FieldError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

// AmbiguousError — селектор удаления совпал с несколькими записями; Nums —
// их номера на оси, по которым удаление можно повторить однозначно.
type AmbiguousError struct {
	Msg  string
	Nums []int
}

func (e *AmbiguousError) Error() string { return e.Msg }

// ConflictError — запись держит что-то другое: операция возможна, но не
// сейчас. UsedBy — кто держит; пусто — причина целиком в Msg.
type ConflictError struct {
	Msg    string
	UsedBy []UsedBy
}

func (e *ConflictError) Error() string { return e.Msg }

func conflictErr(format string, args ...interface{}) error {
	return &ConflictError{Msg: fmt.Sprintf(format, args...)}
}

// Причины пропуска части ввода, у которых нет текста ошибки разбора.
const (
	// SkipSubscriptionURL — строка — URL подписки: подписка контейнер, а не
	// узел, и через добавление сервера не заводится.
	SkipSubscriptionURL = "subscription_url"
	// SkipDuplicate — такая ссылка уже лежит корневым сервером.
	SkipDuplicate = "duplicate"
	// SkipUnrecognized — строка не ссылка, не подписка, не блок `.conf` и не
	// sing-box JSON.
	SkipUnrecognized = "unrecognized: not a share link, a .conf block or sing-box JSON"
)

// SkippedInput — часть ввода, не ставшая узлом. Сама строка в отчёт не
// попадает (ссылки несут секреты, а отчёт уходит в лог) — только номер строки
// ввода, с которой начинается запись (1 — первая; 0 — запись из JSON-документа),
// и имя узла, если оно известно.
type SkippedInput struct {
	Line   int    `json:"line"`
	Tag    string `json:"tag,omitempty"`
	Reason string `json:"reason"`
}

// AddServersRequest — что добавить и куда.
type AddServersRequest struct {
	// Input — то же, что принимает поле добавления источника Конфигуратора:
	// ссылки по строкам, блоки `.conf` WireGuard/AWG, `vpn://`, sing-box
	// JSON (один outbound, массив или документ с `outbounds`).
	Input string
	// Folder — ULID или имя папки (kind=folder); пусто — корень.
	Folder string
	// Tag — тег узла; допустим, только если из Input получился ровно один узел.
	Tag string
	// Detour — цель дозвона каждого добавленного узла; nil — без detour.
	// Цель обязана существовать до добавления (resolveDetour).
	Detour *DetourRef
}

// AddedServer — легший узел.
type AddedServer struct {
	Tag      string   `json:"tag"`
	FolderID string   `json:"folder_id,omitempty"`
	Type     string   `json:"type"`
	Warnings []string `json:"warnings"`
	// Detour — цель дозвона узла; nil — без detour.
	Detour *state.NodeLink `json:"detour,omitempty"`
	// HandshakeDetour — jump-сервер из той же вставки.
	HandshakeDetour *state.NodeLink `json:"handshake_detour,omitempty"`
	// line — место во вводе, как у SkippedInput.
	line int
}

// AddServersResult — исход добавления: легшие узлы и пропущенные части ввода.
type AddServersResult struct {
	Added   []AddedServer
	Skipped []SkippedInput
	// LinksRemoved — detour и handshake_detour на серверы, которых во вводе нет:
	// серверы легли без них.
	LinksRemoved []subscription.DroppedLink
}

// Refuse убирает только что добавленный узел l и переносит его в пропущенные. Ссылка
// соседа по вставке на него остаётся: снятая молча, она не оставила бы следа, а
// недоступную сборка называет.
func (r *AddServersResult) Refuse(st *state.State, l state.NodeLink, reason string) {
	for i, a := range r.Added {
		if a.Tag != l.Tag || a.FolderID != l.FolderID {
			continue
		}
		r.Added = append(r.Added[:i:i], r.Added[i+1:]...)
		r.Skipped = append(r.Skipped, SkippedInput{Line: a.line, Tag: a.Tag, Reason: reason})
		break
	}
	src, node := state.FindNodeByLink(st.Sources, l)
	for i := range st.Sources {
		if &st.Sources[i] != src {
			continue
		}
		if l.FolderID == "" {
			st.Sources = append(st.Sources[:i:i], st.Sources[i+1:]...)
			return
		}
		for k := range src.Nodes {
			if &src.Nodes[k] == node {
				src.Nodes = append(src.Nodes[:k:k], src.Nodes[k+1:]...)
				return
			}
		}
	}
}

// parsedServer — узел, разобранный из ввода, с местом во вводе.
type parsedServer struct {
	node state.Node
	line int
	// detour — тег (во вставке) соседа, через которого узел звонит (SPEC 206).
	detour string
	// handshake — то же для handshake_detour.
	handshake string
}

// AddServers разбирает ввод и кладёт узлы в корень или в папку.
//
// В корне тег уникализируется против всего корневого пространства (как
// Конфигуратор: узлы, Направления, свёртки, системные теги шаблона), а ссылка,
// уже лежащая корневым сервером (Origin.Raw у origin uri), пропускается с
// причиной SkipDuplicate. В папке тег уникализируется против её состава,
// дублей по ссылке там не ищут (как AppendNodesToFolder). Detour, если задан,
// ставится каждому добавленному узлу.
func AddServers(st *state.State, td *template.TemplateData, req AddServersRequest) (*AddServersResult, error) {
	input := strings.TrimSpace(req.Input)
	if input == "" {
		return nil, fieldErr("input", "input is empty")
	}
	folderIdx := -1
	if strings.TrimSpace(req.Folder) != "" {
		idx, err := findFolder(st, req.Folder)
		if err != nil {
			return nil, err
		}
		folderIdx = idx
	}

	var detour *state.NodeLink
	if req.Detour != nil {
		blockTag := template.DefaultDirectionBlockTag
		if td != nil {
			blockTag = td.DirectionBlockTag()
		}
		link, err := resolveDetour(st, KnownRuleTargets(st, td), blockTag, *req.Detour)
		if err != nil {
			return nil, err
		}
		detour = link
	}

	// Обычные адреса прокси — как в поле добавления: в папке подписок не бывает,
	// в корне одиночный адрес остаётся подпиской.
	fallback := len(st.Sources)
	if folderIdx >= 0 {
		fallback = len(st.Sources[folderIdx].Nodes)
		input = subscription.BareProxiesAsLinks(input)
	} else if list, ok := subscription.BareProxyList(input); ok {
		input = list
	}
	parsed, skipped, removed, err := parseServerInput(input, fallback)
	if err != nil {
		return nil, err
	}
	if tag := strings.TrimSpace(req.Tag); tag != "" {
		if len(parsed) != 1 {
			return nil, fieldErr("tag", "tag applies only when the input yields exactly one node (got %d)", len(parsed))
		}
		parsed[0].node.Tag = tag
	}
	if detour != nil {
		// Узел цепочки вставки звонит через соседа (SPEC 206); detour запроса
		// получают остальные — последний хоп и одиночные узлы, так что вся
		// цепочка идёт через него. Вместе с handshake_detour detour не бывает.
		for i := range parsed {
			if parsed[i].detour != "" || parsed[i].handshake != "" {
				continue
			}
			link := *detour
			parsed[i].node.Detour = &link
		}
	}

	res := &AddServersResult{Skipped: skipped, Added: []AddedServer{}, LinksRemoved: removed}
	// Легшие узлы: detour соседей по вставке ставится ПОСЛЕ уникализации
	// тегов, по тегам, под которыми они легли (SPEC 206).
	var placed []placedServer
	folderID := ""
	// Имя сервера одно на всех своих, в папках и выключенных тоже
	// (NODE_LINK.md §3): сверяется финальный тег.
	names := KnownRuleTargets(st, td)
	for _, o := range state.OwnServers(st.Sources) {
		names[o.Tag] = true
	}
	for i := range st.Directions {
		names[st.Directions[i].AutoTag()] = true // и при выключенном автовыборе
	}
	if folderIdx >= 0 {
		folder := &st.Sources[folderIdx]
		folderID = folder.ID
		taken := make(map[string]bool, len(folder.Nodes)+len(parsed))
		for i := range folder.Nodes {
			taken[folder.Nodes[i].Tag] = true
		}
		for _, p := range parsed {
			n := p.node
			config.SeedTailscaleStateDir(&n)
			n.Tag = freeServerTag(names, taken, folder.TagPolicy, n.Tag)
			folder.Nodes = append(folder.Nodes, n)
			placed = append(placed, placedServer{p: p, at: len(folder.Nodes) - 1})
		}
	} else {
		existing := map[string]bool{}
		for i := range st.Sources {
			src := &st.Sources[i]
			if src.Kind == state.SourceKindServer && src.Origin != nil && src.Origin.Kind == state.OriginKindURI && src.Origin.Raw != "" {
				existing[src.Origin.Raw] = true
			}
		}
		for _, p := range parsed {
			n := p.node
			if n.Origin != nil && n.Origin.Kind == state.OriginKindURI {
				if existing[n.Origin.Raw] {
					res.Skipped = append(res.Skipped, SkippedInput{Line: p.line, Tag: n.Tag, Reason: SkipDuplicate})
					continue
				}
				existing[n.Origin.Raw] = true
			}
			config.SeedTailscaleStateDir(&n)
			n.Tag = freeServerTag(names, nil, nil, n.Tag)
			st.Sources = append(st.Sources, state.Source{Node: n, ID: state.MakeULID()})
			placed = append(placed, placedServer{p: p, at: len(st.Sources) - 1})
		}
	}
	nodeAt := func(at int) *state.Node {
		if folderIdx >= 0 {
			return &st.Sources[folderIdx].Nodes[at]
		}
		return &st.Sources[at].Node
	}
	final := make(map[string]string, len(placed))
	for _, pl := range placed {
		final[pl.p.node.Tag] = nodeAt(pl.at).Tag
	}
	for _, pl := range placed {
		n := nodeAt(pl.at)
		if pl.p.detour != "" {
			n.Detour = config.PastedDetourLink(pl.p.detour, final, folderID)
		}
		if pl.p.handshake != "" {
			n.HandshakeDetour = config.PastedDetourLink(pl.p.handshake, final, folderID)
		}
		view := addedView(*n, folderID)
		view.line = pl.p.line
		res.Added = append(res.Added, view)
	}
	for i := range res.LinksRemoved {
		l := &res.LinksRemoved[i]
		if tag := final[l.Tag]; tag != "" {
			l.Tag = tag
		} else if len(placed) == 1 {
			l.Tag = nodeAt(placed[0].at).Tag
		}
	}
	return res, nil
}

// freeServerTag — raw или первое свободное «raw #2»…: свободен и финальный тег
// среди names, и сырой среди узлов папки inFolder. Имя сразу занимается.
func freeServerTag(names, inFolder map[string]bool, policy *state.TagPolicy, raw string) string {
	tag := state.FreeName(raw, func(name string) bool {
		final, _ := state.NodeLinkFinalTag(policy, name)
		return inFolder[name] || names[final]
	})
	if tag == "" {
		return ""
	}
	if inFolder != nil {
		inFolder[tag] = true
	}
	if final, ok := state.NodeLinkFinalTag(policy, tag); ok {
		names[final] = true
	}
	return tag
}

// placedServer — узел ввода и его индекс там, куда он лёг.
type placedServer struct {
	p  parsedServer
	at int
}

func addedView(n state.Node, folderID string) AddedServer {
	warns := make([]string, 0, len(n.Warnings))
	for _, w := range n.Warnings {
		warns = append(warns, w.Code)
	}
	return AddedServer{Tag: n.Tag, FolderID: folderID, Type: bodyType(n.Body), Warnings: warns, Detour: n.Detour, HandshakeDetour: n.HandshakeDetour}
}

// findFolder — индекс папки по ULID, затем по имени. Подписка не папка: её
// состав ведёт провайдер, и узел, положенный руками, снял бы первый же fetch.
func findFolder(st *state.State, ref string) (int, error) {
	ref = strings.TrimSpace(ref)
	idx := -1
	for i := range st.Sources {
		if strings.TrimSpace(st.Sources[i].ID) == ref {
			idx = i
			break
		}
	}
	if idx < 0 {
		for i := range st.Sources {
			k := st.Sources[i].Kind
			if (k == state.SourceKindFolder || k == state.SourceKindSubscription) && strings.TrimSpace(st.Sources[i].Name) == ref {
				idx = i
				break
			}
		}
	}
	if idx < 0 {
		return -1, fmt.Errorf("folder %q: %w", ref, ErrNotFound)
	}
	switch st.Sources[idx].Kind {
	case state.SourceKindFolder:
		return idx, nil
	case state.SourceKindSubscription:
		return -1, fieldErr("folder", "%q is a subscription: its nodes are managed by the provider", ref)
	}
	return -1, fieldErr("folder", "%q is not a folder (kind=%s)", ref, st.Sources[idx].Kind)
}

// parseServerInput — текст → узлы, ветками parseSourceInput Конфигуратора:
// sing-box JSON выкусывается до построчного классификатора, блоки `.conf`
// — до цикла по строкам, `vpn://` разворачивается во все узлы профиля.
// Ни одна часть ввода не пропадает молча: подписки, нераспознанные строки и
// ошибки разбора уходят в skipped. Безымянный узел получает `server-N` от
// fallbackIndex, как в UI. Записи хранения («Copy JSON» источника) не
// принимаются: это вставка папки, а не сервера.
func parseServerInput(input string, fallbackIndex int) ([]parsedServer, []SkippedInput, []subscription.DroppedLink, error) {
	next := fallbackIndex
	nameOr := func(tag string) string {
		if tag = strings.TrimSpace(tag); tag != "" {
			return tag
		}
		next++
		return fmt.Sprintf("server-%d", next)
	}
	var (
		out     []parsedServer
		skipped = []SkippedInput{}
	)
	add := func(line int, tag string, mat *config.ServerNodeMaterial) {
		out = append(out, parsedServer{line: line, node: state.Node{
			Kind:     state.SourceKindServer,
			Enabled:  true,
			Tag:      tag,
			Body:     mat.Body,
			Origin:   &state.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw},
			Warnings: mat.Warnings,
		}})
	}

	jsonNodes, unsupported, removed, isJSON, err := carveSingboxJSON(input)
	if err != nil {
		return nil, nil, nil, fieldErr("input", "sing-box JSON: %s", err.Error())
	}
	if isJSON {
		for _, jn := range jsonNodes {
			tag := nameOr(jn.tag)
			if jn.skip != "" {
				skipped = append(skipped, SkippedInput{Tag: tag, Reason: jn.skip})
				continue
			}
			mat := jn.mat
			if mat == nil {
				var merr error
				mat, merr = config.MaterializeServerNode("", jn.body)
				if merr != nil {
					skipped = append(skipped, SkippedInput{Tag: tag, Reason: merr.Error()})
					continue
				}
			}
			add(0, tag, mat)
			out[len(out)-1].detour, out[len(out)-1].handshake = jn.detour, jn.handshake
		}
		for _, t := range unsupported {
			skipped = append(skipped, SkippedInput{Reason: "unsupported outbound type: " + t})
		}
		return out, skipped, removed, nil
	}

	// Отчёт из записей «Метка: значение» (контракт 1.1.211): узел на запись,
	// происхождение — ссылка записи, предупреждения записи — на узел.
	if recs, ok := subscription.LabelRecordInput(input); ok {
		for _, r := range recs {
			if r.Refused() {
				skipped = append(skipped, SkippedInput{Reason: subscription.LabelRecordRefusal(r)})
				continue
			}
			// Имя записи едет внутри контейнера ссылки, а не фрагментом.
			tag := ""
			if n, perr := subscription.ParseNode(r.Link, nil); perr == nil && n != nil {
				tag = n.Label
			}
			mat, merr := config.MaterializeServerNode(r.Link, nil)
			if merr != nil {
				skipped = append(skipped, SkippedInput{Tag: tag, Reason: merr.Error()})
				continue
			}
			for _, w := range r.Warnings {
				mat.Warnings = append(mat.Warnings, state.NodeWarning{Code: w.Code, Params: w.Params})
			}
			add(0, nameOr(tag), mat)
		}
		return out, skipped, nil, nil
	}

	// Профиль OpenVPN: ввод целиком — один узел (контракт 1.1.251).
	if subscription.IsProfileText(input) {
		mat, tag, _, merr := config.MaterializeProfileNode(input)
		if merr != nil {
			return out, append(skipped, SkippedInput{Reason: subscription.RejectText(merr, "en")}), nil, nil
		}
		add(0, nameOr(tag), mat)
		return out, skipped, nil, nil
	}

	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")
	// Блоки `.conf` режет ExtractWGConfBlocks; номер строки начала блока
	// находится тем же признаком (строка `[Interface]`), блоки идут подряд до
	// конца ввода, поэтому k-й найденный признак — начало k-го блока.
	_, blocks := subscription.ExtractWGConfBlocks(input)
	var blockStarts []int
	for i, l := range lines {
		if strings.EqualFold(strings.TrimSpace(l), "[interface]") {
			blockStarts = append(blockStarts, i+1)
		}
	}
	restEnd := len(lines)
	if len(blockStarts) > 0 {
		restEnd = blockStarts[0] - 1
	}

	for i := 0; i < restEnd; i++ {
		lineNo := i + 1
		line := strings.TrimSpace(lines[i])
		switch {
		case line == "":
			continue
		case subscription.IsSubscriptionURL(line):
			skipped = append(skipped, SkippedInput{Line: lineNo, Reason: SkipSubscriptionURL})
		case subscription.IsAmneziaVPNLink(line):
			mats, verr := config.MaterializeVPNLinkNodes(line)
			if verr != nil {
				skipped = append(skipped, SkippedInput{Line: lineNo, Reason: verr.Error()})
				continue
			}
			for k := range mats {
				add(lineNo, nameOr(mats[k].Tag), &mats[k].ServerNodeMaterial)
			}
		case subscription.IsDirectLink(line):
			tag := uriFragment(line)
			mat, merr := config.MaterializeServerNode(line, nil)
			if merr != nil {
				skipped = append(skipped, SkippedInput{Line: lineNo, Tag: tag, Reason: merr.Error()})
				continue
			}
			add(lineNo, nameOr(tag), mat)
		default:
			skipped = append(skipped, SkippedInput{Line: lineNo, Reason: SkipUnrecognized})
		}
	}

	for k, block := range blocks {
		lineNo := 0
		if k < len(blockStarts) {
			lineNo = blockStarts[k]
		}
		uri, cerr := subscription.ConvertWGConfText(block)
		if cerr != nil {
			skipped = append(skipped, SkippedInput{Line: lineNo, Reason: cerr.Error()})
			continue
		}
		// Тег — из выведенной ссылки (метку считает секция реестра),
		// материал — сам блок: происхождением узла становится текст
		// провайдера со всеми комментариями (SPEC 119).
		tag := uriFragment(uri)
		mat, merr := config.MaterializeServerNode(block, nil)
		if merr != nil {
			skipped = append(skipped, SkippedInput{Line: lineNo, Tag: tag, Reason: merr.Error()})
			continue
		}
		add(lineNo, nameOr(tag), mat)
	}
	return out, skipped, nil, nil
}

// jsonNode — узел, вынутый из вставленного sing-box JSON.
type jsonNode struct {
	tag  string
	body json.RawMessage
	// mat — уже материализованное тело (многоузловой документ, SPEC 206);
	// nil — материализует parseServerInput из body.
	mat *config.ServerNodeMaterial
	// detour — tag другого узла этой же вставки, через который узел звонит.
	detour string
	// handshake — то же для handshake_detour.
	handshake string
	// skip — узел документа не ляжет (fail-closed цепочки), причина.
	skip string
}

// carveSingboxJSON — ветка sing-box JSON (как carveSingboxJSON UI): isJSON
// отделяет «не JSON» (уходит построчному классификатору) от «JSON, но
// битый» (ошибка ввода). unsupported — типы outbound'ов, которые разбор тела
// не взял: они называются в отчёте, а не пропадают.
func carveSingboxJSON(input string) (nodes []jsonNode, unsupported []string, removed []subscription.DroppedLink, isJSON bool, err error) {
	if input == "" || (input[0] != '{' && input[0] != '[') {
		return nil, nil, nil, false, nil
	}
	kind := subscription.ClassifySubscriptionBody(input)
	switch kind {
	case subscription.BodyKindSingboxOutbound:
		// Одиночный outbound — через NodeFromManualConfigJSON: он сохраняет
		// неизвестные типы как есть, ровно как ручная вставка в UI. Compact,
		// а не Unmarshal→Marshal: порядок полей автора сохраняется.
		node, perr := subscription.NodeFromManualConfigJSON([]byte(input))
		if perr != nil {
			return nil, nil, nil, true, perr
		}
		var buf bytes.Buffer
		if cerr := json.Compact(&buf, []byte(input)); cerr != nil {
			return nil, nil, nil, true, cerr
		}
		own, dropped := config.PasteSingleNode(buf.Bytes())
		return []jsonNode{{tag: node.Tag, body: own}}, nil, dropped, true, nil

	case subscription.BodyKindSingboxOutboundArray,
		subscription.BodyKindSingboxConfig,
		subscription.BodyKindSingboxConfigArray:
		doc, perr := config.PasteSingboxDocument(input, kind)
		if perr != nil {
			return nil, nil, nil, true, perr
		}
		// SPEC 206: цель detour — хоп цепочки владельца; каждый хоп ложится
		// своим узлом, владелец звонит через него.
		for _, p := range doc.Nodes {
			nodes = append(nodes, jsonNode{tag: p.Tag, mat: p.Material, detour: p.Detour, handshake: p.Handshake})
		}
		for _, d := range doc.Skipped {
			nodes = append(nodes, jsonNode{tag: d.Tag, skip: d.Reason})
		}
		if len(nodes) == 0 && len(doc.Unsupported) == 0 {
			return nil, nil, nil, true, fmt.Errorf("no outbounds found")
		}
		return nodes, doc.Unsupported, doc.Dropped, true, nil
	}
	return nil, nil, nil, false, nil
}

// uriFragment — `vless://…#name` → "name" (percent-decoded, «+» — сам плюс, не пробел);
// без `#` — "".
func uriFragment(s string) string {
	at := strings.Index(s, "#")
	if at < 0 {
		return ""
	}
	frag := s[at+1:]
	if dec, err := url.PathUnescape(frag); err == nil {
		return strings.TrimSpace(dec)
	}
	return strings.TrimSpace(frag)
}

// bodyType — поле `type` тела sing-box; "" у тела без него.
func bodyType(body json.RawMessage) string {
	var probe struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(body, &probe)
	return probe.Type
}

// bodyExitNode — выбранный выход узла Tailscale.
func bodyExitNode(body json.RawMessage) string {
	var probe struct {
		ExitNode string `json:"exit_node"`
	}
	_ = json.Unmarshal(body, &probe)
	return probe.ExitNode
}

// ServerView — строка списка серверов: корневой узел или член папки.
type ServerView struct {
	Tag  string `json:"tag"`
	Kind string `json:"kind"`
	Type string `json:"type,omitempty"`
	// Enabled — на деле: включены и сам узел, и его папка или подписка.
	Enabled bool `json:"enabled"`
	// OffBy — что выключено: server, source (папка или подписка) или both; пусто у
	// включённого.
	OffBy string `json:"off_by,omitempty"`
	// OffReason — почему узел выключил не человек: слова ядра, которое его не
	// приняло, или разбора, который его не прочёл.
	OffReason string `json:"off_reason,omitempty"`
	FolderID  string `json:"folder_id,omitempty"`
	Folder    string `json:"folder,omitempty"`
	// Настройки записи — под теми же именами, под какими их ставит PATCH
	// /state/servers.
	Detour          *state.NodeLink `json:"detour,omitempty"`
	HandshakeDetour *state.NodeLink `json:"handshake_detour,omitempty"`
	configtypes.NodeRecordFlags
	TaildropDoubleCopy *state.TaildropPeer `json:"taildrop_double_copy,omitempty"`
	ExitNode           string              `json:"exit_node,omitempty"`
}

// offBy — значение поля off_by: что из двух выключено.
func offBy(server, source bool) string {
	switch {
	case server && source:
		return "both"
	case server:
		return "server"
	case source:
		return "source"
	}
	return ""
}

func coreRejection(n *state.Node) string {
	for _, w := range n.Warnings {
		if w.Code != state.WarnCoreRejected {
			continue
		}
		if why := w.Params["reason"]; why != "" {
			return why
		}
		return "rejected by the core"
	}
	return ""
}

// serverView — строка узла; src — его папка или подписка, nil — корень.
func serverView(n *state.Node, src *state.Source) ServerView {
	v := ServerView{Tag: n.Tag, Kind: string(n.Kind), Type: bodyType(n.Body), OffBy: offBy(!n.Enabled, src != nil && !src.Enabled)}
	v.Detour, v.HandshakeDetour, v.NodeRecordFlags, v.TaildropDoubleCopy = n.Detour, n.HandshakeDetour, n.NodeRecordFlags, n.TaildropDoubleCopy
	if v.Type == config.SchemeTailscale {
		v.ExitNode = bodyExitNode(n.Body)
	}
	if v.Enabled = v.OffBy == ""; !n.Enabled {
		v.OffReason = coreRejection(n)
	}
	if n.IsUnsupported() {
		v.OffReason = n.Reason
	}
	if src != nil {
		v.FolderID, v.Folder = src.ID, src.Name
	}
	return v
}

// DeleteServerResult — исход удаления узла.
type DeleteServerResult struct {
	Tag      string `json:"tag"`
	FolderID string `json:"folder_id,omitempty"`
	// LinksRemoved — где сняты NodeLink на узел (detour, хопы цепочек, члены
	// и умолчания групп).
	LinksRemoved []string `json:"links_removed"`
	// DirectionsUpdated — Направления, из `include` которых ушёл тег.
	DirectionsUpdated []string `json:"directions_updated"`
	// Dangling — ссылки на тег по имени, оставленные как есть: цели правил,
	// переменные, detour DNS-серверов, умолчания Направлений. Новую цель
	// выбирает пользователь (как в Конфигураторе: сообщает, не чистит).
	Dangling []string `json:"dangling"`
	// TailscaleStateDir — имя каталога состояния удалённого tailnet-узла;
	// "" — узел не tailnet или каталог задан телом. Сносит его вызывающий:
	// корень каталогов — локальная машина, и у профиля удалённой машины
	// сносить здесь нечего.
	TailscaleStateDir string `json:"-"`
}

// DeleteServer удаляет корневой сервер (folder пуст) или член папки и
// снимает ссылки на него. Тег есть и в корне, и в папке, а folder пуст —
// удаляется корневой.
func DeleteServer(st *state.State, tag, folder string) (*DeleteServerResult, error) {
	return deleteNode(st, state.SourceKindServer, tag, folder)
}

// deleteNode — удаление корневого узла вида kind или члена папки.
func deleteNode(st *state.State, kind state.SourceKind, tag, folder string) (*DeleteServerResult, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, fieldErr("tag", "tag is required")
	}
	res := &DeleteServerResult{Tag: tag, LinksRemoved: []string{}, DirectionsUpdated: []string{}, Dangling: []string{}}
	var (
		removed state.Node
		target  state.NodeLink
		policy  *state.TagPolicy
	)
	if strings.TrimSpace(folder) == "" {
		idx := -1
		for i := range st.Sources {
			if st.Sources[i].Kind == kind && st.Sources[i].Tag == tag {
				idx = i
				break
			}
		}
		if idx < 0 {
			return nil, fmt.Errorf("%s %q in root: %w", kind, tag, ErrNotFound)
		}
		removed = st.Sources[idx].Node
		st.Sources = append(st.Sources[:idx], st.Sources[idx+1:]...)
		target = state.NodeLink{Tag: tag}
	} else {
		fi, err := findFolder(st, folder)
		if err != nil {
			return nil, err
		}
		f := &st.Sources[fi]
		k := -1
		for i := range f.Nodes {
			if f.Nodes[i].Tag == tag {
				k = i
				break
			}
		}
		if k < 0 {
			return nil, fmt.Errorf("node %q in folder %q: %w", tag, folder, ErrNotFound)
		}
		removed = f.Nodes[k]
		f.Nodes = append(f.Nodes[:k], f.Nodes[k+1:]...)
		target = state.NodeLink{FolderID: strings.TrimSpace(f.ID), Tag: tag}
		res.FolderID = target.FolderID
		policy = f.TagPolicy
	}

	if target.FolderID == "" {
		// Корневое имя: строки `include` Направлений гаснут, одиночные ссылки
		// по имени только называются.
		links, dirs, dangling := dropRootName(st, tag)
		res.LinksRemoved = append(res.LinksRemoved, links...)
		res.DirectionsUpdated = append(res.DirectionsUpdated, dirs...)
		res.Dangling = append(res.Dangling, dangling...)
	} else {
		links, dangling := dropNodeLinks(st, target)
		res.LinksRemoved = append(res.LinksRemoved, links...)
		res.Dangling = append(res.Dangling, dangling...)
		res.Dangling = append(res.Dangling, folderTargetRefs(st, policy, removed)...)
	}
	if isTailscaleNode(&removed) {
		res.TailscaleStateDir = config.TailscaleStateDirNameFor(removed.StateDirID, policy.FinalTag(tag))
	}
	return res, nil
}

// isTailscaleNode — tailnet-узел, чей каталог состояния лаунчер ведёт сам
// (тело без явного `state_directory`).
func isTailscaleNode(n *state.Node) bool {
	if n.Kind != state.SourceKindServer || len(n.Body) == 0 {
		return false
	}
	var body map[string]interface{}
	if err := json.Unmarshal(n.Body, &body); err != nil {
		return false
	}
	t, _ := body["type"].(string)
	if strings.ToLower(strings.TrimSpace(t)) != config.SchemeTailscale {
		return false
	}
	_, explicit := body["state_directory"]
	return !explicit
}

// dropContainerLinks снимает члены групп, ссылающиеся на ВЕСЬ контейнер id
// (type folder | subscription, SPEC 201). Возвращает места снятых ссылок.
func dropContainerLinks(st *state.State, id string) []string {
	if id == "" {
		return nil
	}
	places := dropLinks(st, func(l state.NodeLink, _ string) bool {
		return l.IsContainerLink() && strings.TrimSpace(l.FolderID) == id
	})
	return linkPlaceNames(places, func(p state.LinkPlace) string {
		s := &st.Sources[p.Source]
		if p.Node < 0 {
			return s.Tag
		}
		return s.Name + "/" + s.Nodes[p.Node].Tag
	})
}

// dropNodeLinks снимает все NodeLink, адресующие target, в корне и в составе
// контейнеров. Возвращает места снятых ссылок и висячих: handshake_detour не
// снимается, узел с ним выпадет из конфига (state.LinkDrop).
func dropNodeLinks(st *state.State, target state.NodeLink) (removed, dangling []string) {
	var gone, left []state.LinkPlace
	for _, p := range dropLinks(st, func(l state.NodeLink, space string) bool { return l.Addresses(space, target) }) {
		if p.Field == state.LinkFieldHandshakeDetour {
			left = append(left, p)
		} else {
			gone = append(gone, p)
		}
	}
	return nodeLinkPlaceNames(st, gone), nodeLinkPlaceNames(st, left)
}

// nodeLinkPlaceNames — места ссылок на узел для ответа.
func nodeLinkPlaceNames(st *state.State, places []state.LinkPlace) []string {
	return linkPlaceNames(places, func(p state.LinkPlace) string {
		s := &st.Sources[p.Source]
		name := s.Tag
		if s.Kind == state.SourceKindFolder || s.Kind == state.SourceKindSubscription {
			name = s.DisplayName()
		}
		if p.Node < 0 {
			return fmt.Sprintf("source %q", name)
		}
		return fmt.Sprintf("source %q node %q", name, s.Nodes[p.Node].Tag)
	})
}

func dropLinks(st *state.State, match func(l state.NodeLink, space string) bool) []state.LinkPlace {
	return state.EditNodeLinks(st.Sources, func(l state.NodeLink, space string) (state.NodeLink, state.LinkAction) {
		if match(l, space) {
			return l, state.LinkDrop
		}
		return l, state.LinkKeep
	})
}

// linkPlaceNames — места ответа: «держатель.поле», список — один раз, сколько
// бы ссылок из него ни вышло.
func linkPlaceNames(places []state.LinkPlace, holder func(state.LinkPlace) string) []string {
	var out []string
	for i, p := range places {
		if i > 0 && places[i-1] == p {
			continue
		}
		out = append(out, holder(p)+"."+string(p.Field))
	}
	return out
}

// nameRefs — ссылки на корневое имя строкой, которые удаление не правит
// (state.RootNameRefs без ссылок NodeLink: их снимает dropNodeLinks).
func nameRefs(st *state.State, tag string) []string {
	var out []string
	for _, ref := range state.RootNameRefs(st) {
		if !ref.Link && ref.Name == tag {
			out = append(out, ref.Holder)
		}
	}
	return out
}

// folderTargetRefs — ссылки по имени на серверы папки, которых в состоянии
// уже нет (SPEC 205 §13). Тег, который держит корневое имя или другой свой
// сервер, не называется: цель осталась.
func folderTargetRefs(st *state.State, policy *state.TagPolicy, removed ...state.Node) []string {
	held := state.TakenRootTags(st)
	for _, o := range state.OwnServers(st.Sources) {
		held[o.Tag] = true
	}
	out := []string{}
	for i := range removed {
		n := &removed[i]
		tag, ok := state.NodeLinkFinalTag(policy, n.Tag)
		if n.Kind != state.SourceKindServer || !ok || held[tag] {
			continue
		}
		held[tag] = true
		out = append(out, nameRefs(st, tag)...)
	}
	return out
}

// SetServerDetourResult — узел после смены detour.
type SetServerDetourResult struct {
	Tag      string          `json:"tag"`
	FolderID string          `json:"folder_id,omitempty"`
	Detour   *state.NodeLink `json:"detour,omitempty"`
	Previous *state.NodeLink `json:"previous,omitempty"`
}

// SetServerDetour ставит (detour != nil) или снимает (nil) detour у корневого
// сервера (folder пуст) или члена папки. Цель обязана существовать
// (resolveDetour) и не может быть самим узлом. Нужен тестам через debug API:
// повесить узлы на тестовый impair-узел и снять (SPEC 164 ядра).
func SetServerDetour(st *state.State, td *template.TemplateData, tag, folder string, detour *DetourRef) (*SetServerDetourResult, error) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil, fieldErr("tag", "tag is required")
	}
	node, folderID, err := findServerNode(st, tag, folder, "detour")
	if err != nil {
		return nil, err
	}
	res := &SetServerDetourResult{Tag: tag, FolderID: folderID}
	res.Previous = node.Detour
	if detour == nil {
		node.Detour = nil
		return res, nil
	}
	if node.HandshakeDetour != nil {
		return nil, fieldErr(DetourField, "%q is opened through a jump server (handshake_detour); it cannot have both. Clear handshake_detour first. Nothing was changed", tag)
	}
	blockTag := template.DefaultDirectionBlockTag
	if td != nil {
		blockTag = td.DirectionBlockTag()
	}
	link, err := resolveDetour(st, KnownRuleTargets(st, td), blockTag, *detour)
	if err != nil {
		return nil, err
	}
	if link.Tag == tag && link.FolderID == res.FolderID {
		return nil, fieldErr(DetourField, "%q cannot go through itself. Nothing was changed", tag)
	}
	node.Detour = link
	res.Detour = link
	return res, nil
}

// findServerNode — сервер корня (folder пуст), член папки или узел подписки: у
// него обновление эти две настройки сохраняет; what — настройка,
// которую ему ставят, для текста отказа.
func findServerNode(st *state.State, tag, folder, what string) (node *state.Node, folderID string, err error) {
	if strings.TrimSpace(folder) == "" {
		for i := range st.Sources {
			if st.Sources[i].Kind == state.SourceKindServer && st.Sources[i].Tag == tag {
				node = &st.Sources[i].Node
				break
			}
		}
		if node == nil {
			return nil, "", fmt.Errorf("server %q in root: %w", tag, ErrNotFound)
		}
	} else {
		fi, err := findContainer(st, folder)
		if err != nil {
			return nil, "", fmt.Errorf("folder or subscription %q: %w", folder, ErrNotFound)
		}
		f := &st.Sources[fi]
		for i := range f.Nodes {
			if f.Nodes[i].Tag == tag {
				node = &f.Nodes[i]
				break
			}
		}
		if node == nil {
			return nil, "", fmt.Errorf("node %q in folder %q: %w", tag, folder, ErrNotFound)
		}
		folderID = strings.TrimSpace(f.ID)
	}
	if node.Kind != state.SourceKindServer && node.Kind != "" {
		return nil, "", fieldErr("tag", "%q is a %s, not a server: %s applies to servers", tag, node.Kind, what)
	}
	return node, folderID, nil
}
