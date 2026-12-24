// File node_pool.go — пул узлов модели: то, что увидит сборка.
//
// SPEC 118 W5: прежний «кэш превью» умер вместе с ленивым разбором подписок.
// Тела разобраны ОДИН раз — при fetch или миграции — и лежат в состоянии
// (`sources[].nodes[]`). Здесь остаётся ровно то же, что делает сборка:
// раздача имён и эмиссия узлов из тел (config.EmitSources) и сборка цепочек
// (ResolveChainSources). Ни сети, ни парсеров подписок.
//
// Кэш при этом остаётся: эмиссия сотен узлов не бесплатна, а строка списка
// перерисовывается на каждое движение мыши. Но три состояния прежнего
// ленивого кэша («не готов / готов и пуст / есть») схлопнулись в два: данные
// в модели есть всегда, а пул — их производная.
package business

import (
	"fmt"
	"sort"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/internal/debuglog"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// NodePoolInput — снятое с модели для сборки пула. С моделью ничего не делит:
// считать по нему можно в любой горутине.
type NodePoolInput struct {
	generation int
	model      *wizardmodels.WizardModel // снимок
}

// SnapshotNodePool снимает вход сборки пула. Только UI-поток.
func SnapshotNodePool(model *wizardmodels.WizardModel) (*NodePoolInput, error) {
	if model == nil {
		return nil, fmt.Errorf("wizard model is nil")
	}
	return &NodePoolInput{generation: model.NodePoolGeneration, model: model.Snapshot()}, nil
}

// NodePoolBuild — собранный, но ещё не записанный в модель пул.
type NodePoolBuild struct {
	// ErrorCount — число источников, из которых не родилось ни одного узла
	// (для строки статуса).
	ErrorCount int

	generation int
	nodes      []*config.ParsedNode
	bySource   map[int][]*config.ParsedNode
}

// RebuildNodePool собирает пул и сразу пишет его в модель. Только UI-поток;
// в фоне — SnapshotNodePool, Build и Apply.
//
// Возвращает число источников без узлов и ошибку только на фатальных сбоях.
func RebuildNodePool(model *wizardmodels.WizardModel) (int, error) {
	in, err := SnapshotNodePool(model)
	if err != nil {
		return 0, err
	}
	built := in.Build()
	built.Apply(model)
	return built.ErrorCount, nil
}

// Apply пишет собранный пул в модель:
//   - model.NodePool — все узлы всех источников с ФИНАЛЬНЫМИ тегами;
//   - model.NodePoolBySource — те же узлы по индексу источника.
//
// Возвращает false и ничего не пишет, если состав источников сменился после
// начала сборки: узлы и индексы относятся к старому списку, пул надо собрать
// заново. Только UI-поток.
func (b *NodePoolBuild) Apply(model *wizardmodels.WizardModel) bool {
	if model.NodePoolGeneration != b.generation {
		return false
	}
	model.NodePool = b.nodes
	model.NodePoolBySource = b.bySource
	return true
}

// Build собирает пул по снимку. Один снимок — одна сборка.
func (in *NodePoolInput) Build() *NodePoolBuild {
	timing := debuglog.StartTiming("wizardNodePool")
	defer timing.EndWithDefer()

	built := &NodePoolBuild{generation: in.generation}
	pc := namingParserConfig(in.model)
	systemTags := templateSystemTags(in.model)
	totalSources := len(pc.ParserConfig.Proxies)
	if totalSources == 0 {
		return built
	}

	nodesBySource, allNodes, errorCount := emitPoolNodes(pc, systemTags)

	debuglog.DebugLog("wizardNodePool: collected %d nodes from %d sources (empty: %d)", len(allNodes), totalSources, errorCount)

	// SPEC 110: источники-цепочки становятся узлами ровно тем же вызовом,
	// что и на сборке, — иначе пул показывал бы не тот состав, из которого
	// собирается конфиг (баг #91: фильтр Направления «не брал» цепочку).
	//
	// Позиции цепочек резолвятся тем же единым резолвом NodeLink, что и на
	// сборке: без него хоп на узел папки не превратился бы в финальный тег.
	directions := nodePoolDirectionTags(pc)
	linkTargets := config.BuildNodeLinkTargets(pc.ParserConfig.Proxies, nodesBySource, nodePoolRootTargets(directions, systemTags))
	config.ResolveCanonicalChainHops(pc, linkTargets)
	chainPool, broken, _ := config.ResolveChainSources(
		pc, allNodes, nodesBySource, directions)
	for _, b := range broken {
		debuglog.DebugLog("wizardNodePool: chain %q did not become a node: %s", b.Tag, b.Reason)
	}

	built.ErrorCount = errorCount
	built.nodes = chainPool
	if len(nodesBySource) > 0 {
		built.bySource = nodesBySource
	}
	return built
}

// namingParserConfig — вход раздачи имён: тот же, что у генератора. Записи
// Направлений слиты с шаблоном и пресетами: автовыбор шаблонного Направления в
// самой записи не лежит, а имя его двойника свёртку вытесняет. Модель, которую
// сборка не примет (generatorParserConfig вернул ошибку), — проекцией как есть.
func namingParserConfig(model *wizardmodels.WizardModel) *config.ParserConfig {
	pc, err := generatorParserConfig(model)
	if err != nil {
		return model.AsParserConfig()
	}
	return &pc
}

// emitPoolNodes — проход 1 пула: узлы источников с финальными тегами, той же
// раздачей имён, что у сборки (config.EmitSources). Цепочек здесь ещё нет (их
// собирает ResolveChainSources). Ключ карты — индекс источника. Мутирует pc.
func emitPoolNodes(pc *config.ParserConfig, systemTags []string) (map[int][]*config.ParsedNode, []*config.ParsedNode, int) {
	nodesBySource := make(map[int][]*config.ParsedNode, len(pc.ParserConfig.Proxies))
	allNodes := make([]*config.ParsedNode, 0)
	errorCount := 0

	config.EmitSources(pc, config.EmitSourcesOptions{SystemTags: systemTags}, func(i int, emitted *config.CanonicalEmitResult) bool {
		for _, w := range emitted.Warnings {
			debuglog.DebugLog("wizardNodePool: source %d: %s", i+1, w)
		}
		nodes := emitted.Nodes
		if len(nodes) == 0 {
			errorCount++
			return true
		}
		for _, n := range nodes {
			n.SourceIndex = i
		}
		nodesBySource[i] = nodes
		allNodes = append(allNodes, nodes...)
		return true
	})

	return nodesBySource, allNodes, errorCount
}

// SourceNodesAsBuilt — узлы источника at под тегами собранного конфига: для
// списков, которые показывают один источник. Выключенный источник в конфиг не
// идёт и имён ни с кем не делит — его узлы нумеруются сами в себе.
func SourceNodesAsBuilt(model *wizardmodels.WizardModel, at int) *config.CanonicalEmitResult {
	out := &config.CanonicalEmitResult{}
	if model == nil || at < 0 || at >= len(model.Sources) {
		return out
	}
	if ps := model.Sources[at].ToProxySourceV4(); ps.Disabled {
		return config.EmitCanonicalSource(ps, at, map[string]int{})
	}
	config.EmitSources(namingParserConfig(model), config.EmitSourcesOptions{SystemTags: templateSystemTags(model)}, func(i int, emitted *config.CanonicalEmitResult) bool {
		if i == at {
			out = emitted
		}
		return i < at
	})
	return out
}

// nodePoolDirectionTags — теги Направлений и их двойников после прохода 0
// (выключенные из pc уже выпали): позиция цепочки вправе ссылаться на
// Направление, и без этого списка такая цепочка деградировала бы в пуле с
// причиной «позиция не найдена», хотя в конфиге собирается (там тот же список
// строит генератор).
func nodePoolDirectionTags(pc *config.ParserConfig) map[string]bool {
	tags := make(map[string]bool, len(pc.ParserConfig.Outbounds))
	for _, d := range pc.ParserConfig.Outbounds {
		if d.Tag != "" && !d.Disabled {
			tags[d.Tag] = true
		}
	}
	return tags
}

// nodePoolRootTargets — цели корневого пространства для резолва NodeLink:
// Направления и системные теги (узлы и replace-теги добавляет сам
// BuildNodeLinkTargets по проекции источников).
func nodePoolRootTargets(directions map[string]bool, systemTags []string) []string {
	out := make([]string, 0, len(directions)+len(systemTags))
	for tag := range directions {
		out = append(out, tag)
	}
	out = append(out, systemTags...)
	sort.Strings(out)
	return out
}

// InvalidateNodePool снимает пул, чтобы следующий потребитель (Sources
// Refresh, View, вкладка Preview в Edit Outbound) пересобрал его.
// Зовётся всякий раз, когда меняется состав источников или их тег-политика.
func InvalidateNodePool(model *wizardmodels.WizardModel) {
	if model == nil {
		return
	}
	model.NodePoolGeneration++
	model.NodePool = nil
	model.NodePoolBySource = nil
	model.AvailableOutboundsMemoRev = 0
	model.AvailableOutboundsMemoTags = nil
	model.FinalTagHoldersMemoRev = 0
	model.FinalTagHoldersMemoPresets = ""
	model.FinalTagHoldersMemo = nil
	// Счётчики узлов выведены из пула и пережить его не могут: иначе список
	// Sources показывал бы числа от прошлого состава.
	model.SourceNodeCounts = nil
}

// TailscaleEndpointTags — финальные теги узлов схемы `tailscale` в пуле
// (SPEC 122 §2.4).
//
// DNS-сервер типа `tailscale` ссылается полем `endpoint` на ТЕГ УЗЛА в
// собранном конфиге, то есть на финальный тег — тот, что уже прошёл
// тег-политику контейнера. Пул его и несёт (RebuildNodePool эмитит источники
// той же раздачей имён, что и сборка), поэтому список берётся отсюда,
// а не из состояния.
//
// Пул может быть не построен (ленивый кэш) — тогда список пуст, и форма
// показывает текстовое поле вместо выбора. Это ТРЕТЬЕ состояние, а не
// «узлов нет»: сама форма ничего не объявляет потерянным.
func TailscaleEndpointTags(model *wizardmodels.WizardModel) []string {
	if model == nil {
		return nil
	}
	var out []string
	for _, n := range model.NodePool {
		if n == nil || n.Scheme != config.SchemeTailscale {
			continue
		}
		if tag := strings.TrimSpace(n.Tag); tag != "" {
			out = append(out, tag)
		}
	}
	sort.Strings(out)
	return out
}

// NodesForDirectionPicker — узлы, которые предлагаются в выборе НАПРАВЛЕНИЯ.
//
// Отличается от полного пула ровно одним: служебные узлы (релеи провайдера,
// SPEC 120) по умолчанию не предлагаются — релей это дозвонщик внутри чужого
// маршрута, а не «страна», которую выбирают. Подписка может это
// переопределить своей галкой `RelaysInDirections`: тогда её релеи идут в выбор как
// обычные узлы.
//
// Пул при этом НЕ фильтруется: в конфиг релей попадает всегда (иначе detour
// на него повис бы), и в позициях цепочки он виден тоже всегда — там он и
// нужен. Отсюда отдельная функция, а не правка RebuildNodePool.
func NodesForDirectionPicker(model *wizardmodels.WizardModel) []*config.ParsedNode {
	if model == nil {
		return nil
	}
	// Какие источники разрешили свои релеи в выборе.
	exposed := make(map[int]bool, len(model.Sources))
	for i := range model.Sources {
		if model.Sources[i].RelaysInDirections {
			exposed[i] = true
		}
	}
	out := make([]*config.ParsedNode, 0, len(model.NodePool))
	for _, n := range model.NodePool {
		if n == nil {
			continue
		}
		if n.Service && !exposed[n.SourceIndex] {
			continue
		}
		// SPEC 122: вторая точка того же правила — узел tailnet без
		// exit_node выходом в интернет не является. Первая живёт в
		// config.FilterDirectionCandidatePool (сборка).
		if !n.IsExitCapable() {
			continue
		}
		out = append(out, n)
	}
	return out
}
