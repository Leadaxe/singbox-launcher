package tabs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	fynetooltip "github.com/dweymouth/fyne-tooltip"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/importrules"
	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/jsonfmt"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	sourceDetourHintText         = "Connections go through the chosen server first — a proxy chain."
	sourcePreviewNoCacheHintText = "Disabled subscriptions are not auto-fetched, so this one has no nodes yet. Click below to fetch it once without enabling it."
	sourceTagVarsHintText        = "Variables (work in both fields): {$tag} original node tag · {$server} address · {$port} port · {$scheme} protocol (also {$protocol}) · {$label} name from the link's #fragment · {$comment} comment · {$num} node number from 1"
)

// Min heights for Source Edit dialog tab bodies (child window; do not use main window canvas before Show).
const (
	sourceEditSettingsScrollMinH float32 = 260
	sourceEditJSONScrollMinH     float32 = 380
	// С полем «добавит сборка» высота делится между ним и редактором: окно
	// не должно вырасти от второго поля.
	sourceEditJSONWithAddsMinH float32 = 240
	sourceEditJSONAddsMinH     float32 = 100
)

// previewNodeCap — сколько узлов вкладка JSON выводит текстом.
//
// SPEC 118 W6: вкладка Preview больше не ограничена — она рисует
// widget.List, а тот виртуализирует прокрутку сам, и обрезка списка узлов
// подписки скрывала бы от пользователя половину его собственных галок. А вот
// вкладка JSON выводит ОДИН текст в MultiLineEntry, у которого виртуализации
// нет (fyne-io/fyne#2935): полтысячи outbound'ов там — секунды на
// перерисовку кадра. Обрезка честная — статус-строка называет её вслух.
const previewNodeCap = 200

// previewParseReasonsBlock — блок причин отбраковки; nil, если причин нет
// (показывать нечего, и пустая рамка только шумит).
//
// SPEC 116 W11: с вкладки Preview этот блок УБРАН — построчные причины взяли
// ⚠-строки самих записей, а списком из двухсот причин над списком из двухсот
// узлов пользоваться было нельзя. Живёт он теперь в Overview, где собрана
// диагностика источника целиком (обрезка капом, merge, потерянные члены
// групп) — то, что к одной строке состава не привязывается.
//
// Wrapping обязателен у каждой строки: Label без него отдаёт всю строку как
// min-width и раздувает окно источника на весь экран (fyne-ловушка), а причины
// тут длинные по построению — «empty user id — the server returned a
// placeholder, subscription may be expired».
func previewParseReasonsBlock(reasons []string) fyne.CanvasObject {
	if len(reasons) == 0 {
		return nil
	}
	items := make([]fyne.CanvasObject, 0, len(reasons)+1)
	head := widget.NewLabel(locale.T("Why nodes were rejected:"))
	head.Wrapping = fyne.TextWrapWord
	head.Importance = widget.WarningImportance
	head.TextStyle = fyne.TextStyle{Bold: true}
	items = append(items, head)
	for _, reason := range reasons {
		lbl := widget.NewLabel("• " + reason)
		lbl.Wrapping = fyne.TextWrapWord
		lbl.Importance = widget.MediumImportance
		lbl.TextStyle = fyne.TextStyle{Italic: true}
		items = append(items, lbl)
	}
	return container.NewVBox(items...)
}

// setNodeEnabled включает или выключает узел источника (SPEC 118 Т2).
//
// Отметка живёт ОДНИМ полем — `node.enabled`, по сырому тегу узла
// (идентичность в рамках источника). Прежней карты выключенных с временами и
// TTL больше нет: узел, исчезнувший из подписки, исчезает вместе со своей
// отметкой на первом же достоверном merge.
//
// SPEC 117: правит canonical state.Source (в окне — его рабочую deep-copy;
// до модели отметки доезжают на Save вместе со всей копией).
func setNodeEnabled(src *wizardmodels.Source, rawTag string, enabled bool) {
	if src == nil || rawTag == "" {
		return
	}
	// Через corestate.Node.SetNodeEnabled, а не присваиванием: включение
	// рукой стирает вердикт ядра (SPEC 132, PARSING_PRINCIPLES §9.4) — человек сказал
	// «пробуй снова», и следующая сборка проверит узел заново.
	for i := range src.Nodes {
		if src.Nodes[i].Tag == rawTag {
			src.Nodes[i].SetNodeEnabled(enabled)
		}
	}
	// Узловой источник (server/chain/auto): узел один, и он сам источник.
	if len(src.Nodes) == 0 && src.Tag == rawTag {
		src.Node.SetNodeEnabled(enabled)
	}
}

// nodeEnabledInSource — включён ли узел с таким сырым тегом (SPEC 118 Т2:
// отметка живёт полем node.enabled, отдельной карты выключенных нет).
func nodeEnabledInSource(src *wizardmodels.Source, rawTag string) bool {
	if src == nil || rawTag == "" {
		return true
	}
	for i := range src.Nodes {
		if src.Nodes[i].Tag == rawTag {
			return src.Nodes[i].Enabled
		}
	}
	if src.Tag == rawTag {
		return src.Enabled
	}
	return true
}

// sourceOriginURI — исходная строка узла (share-URI либо текст sing-box
// JSON), из которой собрано его тело. В модели v7 её дом — origin.raw.
func sourceOriginURI(p *wizardmodels.Source) string {
	if p == nil || p.Origin == nil {
		return ""
	}
	return p.Origin.Raw
}

// setSourceOriginURI — правка происхождения узла в рабочем буфере.
//
// Тело здесь НЕ пересобирается: материализация идёт на Save
// (materializeScratchServer), одним разбором на всю правку, а не на каждое
// нажатие клавиши.
func setSourceOriginURI(p *wizardmodels.Source, uri string) {
	if p == nil {
		return
	}
	if uri == "" {
		if p.Origin != nil && !p.Origin.IsJSON() {
			p.Origin = nil
		}
		return
	}
	// Вид определяется ФОРМОЙ текста, а не прибит к "uri": в это же поле
	// вставляют блок wg-quick (SPEC 119) и JSON узла (SPEC 157), и записать
	// им kind=uri значило бы потерять вид происхождения на первом же Save —
	// узел перестал бы пересобираться из своего исходника, а Regen разбирал
	// бы объект как ссылку и падал на «no scheme».
	p.Origin = &wizardmodels.Origin{Kind: subscription.OriginKindOfText(uri), Raw: uri}
}

// uriEntryMinHeightFor — минимальная высота поля происхождения.
//
// У ссылки хватает пары строк (она и есть одна строка, перенос — для
// длинных), а блок wg-quick без запаса читать невозможно: у Proton это два
// десятка строк с комментариями (SPEC 119).
func uriEntryMinHeightFor(p *wizardmodels.Source) float32 {
	if p != nil && p.Origin != nil && p.Origin.Kind == wizardmodels.OriginKindWGIni {
		return 320
	}
	return 60
}

// cloneSource — явная deep-copy state.Source для рабочего буфера окна
// источника (SPEC 117, риск Р4).
//
// Поверхностная копия разделила бы Nodes/Replace/Meta/Skip с моделью:
// правка в форме утекала бы в модель до Save и переживала Cancel.
// Копируются все ссылочные поля; вложенные значения Options/Filters/Patch
// (map[string]interface{}) копируются на верхнем уровне — глубже форма их
// не мутирует, только заменяет целиком.
//
// go1.20 (риск Р9): без slices./maps. — ручные append/копии карт.
// cloneCanonicalNode — глубокая копия канонического Node v7 (SPEC 118):
// Origin/Body/Detour/Hops/Group — ссылочные, буфер формы обязан владеть
// своими экземплярами. Без slices./maps. (go1.20-гард win7-сборки).
func cloneCanonicalNode(n wizardmodels.Node) wizardmodels.Node {
	c := n
	if n.Origin != nil {
		o := *n.Origin
		c.Origin = &o
	}
	if n.Body != nil {
		c.Body = append(json.RawMessage(nil), n.Body...)
	}
	if n.Detour != nil {
		d := *n.Detour
		c.Detour = &d
	}
	if n.Hops != nil {
		c.Hops = append([]wizardmodels.NodeLink(nil), n.Hops...)
	}
	if n.Group != nil {
		g := *n.Group
		g.Members = append([]wizardmodels.NodeLink(nil), n.Group.Members...)
		if n.Group.Default != nil {
			d := *n.Group.Default
			g.Default = &d
		}
		// Хвост ревью W1: Strategy глубоко — *TemplateInt
		// (Tolerance/PoolTolerance) не должны разделяться указателями с
		// моделью, даже пока TemplateInt replace-not-mutate.
		g.Strategy = *n.Group.Strategy.Clone()
		c.Group = &g
	}
	return c
}

// deepCopySourceForFetch готовит снимок источника к передаче в горутину
// одноразового fetch'а (SPEC 116 W13).
//
// ОДНА реализация на обе точки кнопки обновления — строку списка
// (refreshOneSourceFromUI) и «Fetch now» окна источника (triggerOneShotFetch).
// Разойдясь, они уже расходились: окно копировало Skip/Nodes/PendingDisabled,
// строка — одну Meta, и горутина строки уезжала с backing-массивами модели,
// по которым UI-поток в это же время рисует список, а merge ходит своими
// проходами. Новое ссылочное поле Source, которое читает или пишет fetch,
// добавлять сюда — второго места нет.
//
// go1.20-гард (win7-сборка CI): без slices./maps. — ручные копии.
func deepCopySourceForFetch(s *wizardmodels.Source) {
	if s == nil {
		return
	}
	if s.Meta != nil {
		metaCopy := *s.Meta
		s.Meta = &metaCopy
	}
	if s.Skip != nil {
		sk := make([]map[string]string, len(s.Skip))
		for i, mp := range s.Skip {
			if mp == nil {
				continue
			}
			mm := make(map[string]string, len(mp))
			for k, v := range mp {
				mm[k] = v
			}
			sk[i] = mm
		}
		s.Skip = sk
	}
	if s.Nodes != nil {
		nn := make([]wizardmodels.Node, len(s.Nodes))
		for i := range s.Nodes {
			nn[i] = cloneCanonicalNode(s.Nodes[i])
		}
		s.Nodes = nn
	}
	if s.PendingDisabled != nil {
		s.PendingDisabled = append([]string(nil), s.PendingDisabled...)
	}
	s.Identity = s.Identity.Clone()
	s.ImportRules, s.ImportRulesEnabled = cloneImportRules(s)
}

// cloneImportRules — свои слайс правил и тумблер. Условия внутри правила не
// копируются: редактор правила заменяет их целиком, а не правит на месте.
func cloneImportRules(s *wizardmodels.Source) ([]importrules.Rule, *bool) {
	var enabled *bool
	if s.ImportRulesEnabled != nil {
		v := *s.ImportRulesEnabled
		enabled = &v
	}
	return append([]importrules.Rule(nil), s.ImportRules...), enabled
}

func cloneSource(src *wizardmodels.Source) wizardmodels.Source {
	if src == nil {
		return wizardmodels.Source{}
	}
	c := *src
	if src.Skip != nil {
		c.Skip = make([]map[string]string, len(src.Skip))
		for i, m := range src.Skip {
			if m == nil {
				continue
			}
			mm := make(map[string]string, len(m))
			for k, v := range m {
				mm[k] = v
			}
			c.Skip[i] = mm
		}
	}
	if src.TagPolicy != nil {
		t := *src.TagPolicy
		c.TagPolicy = &t
	}
	if src.Update != nil {
		u := *src.Update
		if src.Update.AutoRefresh != nil {
			b := *src.Update.AutoRefresh
			u.AutoRefresh = &b
		}
		c.Update = &u
	}
	if src.Meta != nil {
		m := *src.Meta
		if src.Meta.UserInfo != nil {
			ui := *src.Meta.UserInfo
			m.UserInfo = &ui
		}
		if src.Meta.ProviderAnnounce != nil {
			pa := *src.Meta.ProviderAnnounce
			m.ProviderAnnounce = &pa
		}
		c.Meta = &m
	}
	// SPEC 118 (W1): канонические поля v7 — глубокая копия, иначе правки
	// буфера формы утекали бы в модель до Save (тот же контракт, что у
	// остальных полей выше).
	c.Node = cloneCanonicalNode(src.Node)
	if src.Nodes != nil {
		c.Nodes = make([]wizardmodels.Node, len(src.Nodes))
		for i := range src.Nodes {
			c.Nodes[i] = cloneCanonicalNode(src.Nodes[i])
		}
	}
	if src.Replace != nil {
		r := *src.Replace
		// Хвост ревью W1: deep-copy *TemplateInt внутри стратегии, а не
		// копия структуры с разделяемыми указателями.
		r.Strategy = src.Replace.Strategy.Clone()
		c.Replace = &r
	}
	if src.UpdateStatus != nil {
		us := *src.UpdateStatus
		us.Warnings = append([]wizardmodels.FetchWarning(nil), src.UpdateStatus.Warnings...)
		c.UpdateStatus = &us
	}
	// SPEC 118 W3: одноразовые отметки выключения (вердикт O2) — свой слайс.
	if src.PendingDisabled != nil {
		c.PendingDisabled = append([]string(nil), src.PendingDisabled...)
	}
	// Поля идентификации правятся на месте (state.editIdentity): общий с
	// моделью указатель пропускал правку UA/HWID мимо Cancel.
	c.Identity = src.Identity.Clone()
	c.ImportRules, c.ImportRulesEnabled = cloneImportRules(src)
	return c
}

// mergeEditedSourceIntoModel — data-часть Save окна источника: рабочая
// deep-copy записывается в canonical `m.Sources[sourceIndex]` ЦЕЛИКОМ,
// полевого маппинга (бывший applyProxyEditToSource) больше нет.
//
// SPEC 118 W3 (фикс ревью, блокер 2): runtime-поля fetch'а берутся из ЖИВОЙ
// записи модели, а не из снимка окна — one-shot fetch вкладки Preview и
// фоновый fetch могли обновить их, пока окно открыто, и запись снимка
// целиком молча откатывала бы свежие nodes[]/updateStatus. Поверх живых
// полей применяются ТОЛЬКО оконные правки включённости — по тегам из
// журнала тумблеров (enabledEdits), а не слепым снимком состава:
// так побеждают и свежий fetch, и то, что пользователь реально нажал.
//
// Вынесена из applySourceEditToModel, чтобы контракт Save был проверяем
// тестом без presenter'а/Fyne (сама applySourceEditToModel лишь добавляет
// пересчёт превью и перерисовку списков).
func mergeEditedSourceIntoModel(
	m *wizardmodels.WizardModel,
	sourceIndex int,
	edited *wizardmodels.Source,
	enabledEdits map[string]bool,
) {
	if m == nil || edited == nil || sourceIndex < 0 || sourceIndex >= len(m.Sources) {
		return
	}
	live := &m.Sources[sourceIndex]
	// Runtime-поля источника формой не правятся (кроме журналируемых
	// тумблеров ниже) — переносим их из актуальной записи.
	edited.Meta = live.Meta
	edited.Update = live.Update
	edited.MaxNodes = live.MaxNodes
	edited.Nodes = live.Nodes
	edited.UpdateStatus = live.UpdateStatus
	edited.PendingDisabled = live.PendingDisabled
	// Оконные тумблеры — поверх живых полей: правка из окна доезжает даже
	// до узлов, родившихся фоновым fetch'ем после открытия.
	for tag, enabled := range enabledEdits {
		setNodeEnabled(edited, tag, enabled)
	}
	// SPEC 122 норма 2: смена тег-политики контейнера меняет финальный тег
	// ВСЕМ его узлам сразу — каталоги состояния tailnet переезжают тем же
	// движением. Здесь, а не в GC: для GC переименование неотличимо от
	// «узел удалили», и ключ устройства уехал бы в снос.
	//
	// До записи снимка: состав берётся из ЖИВОЙ записи (edited.Nodes уже
	// равен live.Nodes выше), а старая политика читается только пока она в
	// модели.
	wizardbusiness.FreezeTailscaleStateDirsForTagPolicy(live, live.TagPolicy, edited.TagPolicy)
	// Свёртка до правки: после записи снимка прежнего тега взять негде.
	replaceBefore := live.Replace
	m.Sources[sourceIndex] = *edited
	// Переименование свёртки — смена КОРНЕВОГО имени: ссылки на прежний тег
	// (цели правил, route.final, опции Направлений, позиции цепочек, detour)
	// переписываются тем же обходом, что у Направления (NODE_LINK.md §6
	// правило 1). После записи снимка: ссылки самого источника переписываются
	// тоже. Выбор в селекторах ядра по прежнему тегу протухает — об этом
	// предупреждает staleSelectionAfterEdit.
	wizardbusiness.RenameFoldRefs(m, replaceBefore, edited.Replace)
}

// mainDirectionRefusalForSave — отказ сохранения, если правка оставит главное
// Направление без серверов (wizardbusiness.MainDirectionDetourRefusal).
// Судится копия модели с правкой; сама модель не меняется.
func mainDirectionRefusalForSave(
	m *wizardmodels.WizardModel,
	editingNode bool,
	link wizardmodels.NodeLink,
	sourceIndex int,
	edited *wizardmodels.Source,
	enabledEdits map[string]bool,
) string {
	if m == nil || edited == nil {
		return ""
	}
	var after *wizardmodels.WizardModel
	if editingNode {
		after = wizardbusiness.ModelWithNodeEdit(m, link, edited.Node)
	} else {
		if sourceIndex < 0 || sourceIndex >= len(m.Sources) {
			return ""
		}
		// Состав контейнера — из живой записи, тумблеры окна поверх, как у
		// mergeEditedSourceIntoModel.
		probe := *edited
		probe.Nodes = append([]wizardmodels.Node(nil), m.Sources[sourceIndex].Nodes...)
		for tag, enabled := range enabledEdits {
			setNodeEnabled(&probe, tag, enabled)
		}
		after = wizardbusiness.ModelWithSourceEdit(m, sourceIndex, probe)
	}
	if after == nil {
		return ""
	}
	return wizardbusiness.MainDirectionDetourRefusal(m, after, edited)
}

// applySourceEditToModel — путь Save окна источника (SPEC 117, Т4).
// До этого вызова ни одна правка формы модели не касается — Cancel
// закрывает окно без следов.
func applySourceEditToModel(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	m *wizardmodels.WizardModel,
	sourceIndex int,
	edited *wizardmodels.Source,
	enabledEdits map[string]bool,
) []string {
	if m == nil || edited == nil || sourceIndex < 0 || sourceIndex >= len(m.Sources) {
		return nil
	}
	affected := wizardbusiness.RetargetAfterFolderTagPolicy(m, func() {
		mergeEditedSourceIntoModel(m, sourceIndex, edited, enabledEdits)
	})
	afterSourceEditApplied(presenter, guiState, m)
	if len(affected) > 0 {
		presenter.RefreshDNSListAndSelects()
	}
	return affected
}

// mergeEditedNodeIntoModel — data-часть Save, когда окно открыто на УЗЕЛ
// внутри контейнера.
//
// Пишется ровно узел по своему адресу, а не строка целиком: состав, runtime
// fetch'а и настройки контейнера окну узла не принадлежат, и запись снимком
// откатила бы их. Возвращает false, если узел исчез, — Save тогда ничего не
// делает, как и при исчезнувшей строке.
func mergeEditedNodeIntoModel(
	m *wizardmodels.WizardModel,
	link wizardmodels.NodeLink,
	edited *wizardmodels.Source,
) bool {
	if m == nil || edited == nil {
		return false
	}
	live := wizardbusiness.NodeByLink(m, link)
	if live == nil {
		return false
	}
	*live = edited.Node
	return true
}

// applyNodeEditToModel — путь Save окна, открытого на узел контейнера.
func applyNodeEditToModel(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	m *wizardmodels.WizardModel,
	link wizardmodels.NodeLink,
	edited *wizardmodels.Source,
) {
	if !mergeEditedNodeIntoModel(m, link, edited) {
		return
	}
	afterSourceEditApplied(presenter, guiState, m)
}

// afterSourceEditApplied — общий хвост Save: пересчёт превью, инвалидация
// пула и перерисовка списков. Один на обе ветки, чтобы правка узла и правка
// строки не разъехались по набору обновлений.
func afterSourceEditApplied(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	m *wizardmodels.WizardModel,
) {
	m.BumpRevision()
	m.PreviewNeedsParse = true
	wizardbusiness.InvalidateNodePool(m)
	wizardbusiness.InvalidateSourceNodeCounts(m)
	presenter.RefreshOutboundsConfiguratorList()
	presenter.ScheduleRefreshOutboundOptionsDebounced()
	presenter.MarkAsChanged()
	if guiState.RefreshSourcesList != nil {
		guiState.RefreshSourcesList()
	}
}

// sourceView — что за вид строки открыт в окне источника.
//
// Единственный реестр видов на всё окно. Каждый kind называет себя ЯВНО:
// формулировка вычитанием («не сервер и не цепочка ⇒ контейнер») уже стоила
// нам дыры Д3, когда auto-источник молча достался ветке подписки.
//
// Вид отвечает на три разных вопроса, и смешивать их нельзя:
//   - isNode: у строки есть СОБСТВЕННЫЙ узел (тег, origin, тело) — server,
//     chain, auto, unsupported;
//   - isContainer: у строки есть СОСТАВ (nodes[]) — folder, subscription;
//   - остальные поля — частные ветки формы.
type sourceView struct {
	kind        wizardmodels.SourceKind
	isServer    bool
	isChain     bool
	isAuto      bool
	isFolder    bool
	isSub       bool
	isUnsupport bool
	// isNode — строка сама себе узел (состава нет).
	isNode bool
	// isContainer — у строки есть состав nodes[].
	isContainer bool
}

// sourceViewOf — единственная точка, где kind превращается в набор признаков.
func sourceViewOf(kind wizardmodels.SourceKind) sourceView {
	v := sourceView{kind: kind}
	switch kind {
	case wizardmodels.SourceKindServer:
		v.isServer, v.isNode = true, true
	case wizardmodels.SourceKindChain:
		v.isChain, v.isNode = true, true
	case wizardmodels.SourceKindAuto:
		v.isAuto, v.isNode = true, true
	case wizardmodels.SourceKindUnsupported:
		v.isUnsupport, v.isNode = true, true
	case wizardmodels.SourceKindFolder:
		v.isFolder, v.isContainer = true, true
	case wizardmodels.SourceKindSubscription:
		v.isSub, v.isContainer = true, true
	default:
		// Неизвестный вид: контейнером его считать нельзя (состава может не
		// быть), узлом — тоже. Форма покажет минимум, а не чужую ветку.
	}
	return v
}

// showSourceEditWindow opens Settings | Preview | JSON for one proxy source (SPEC 026).
//
// Открывает СТРОКУ КОРНЯ (папку, подписку, узел). Узел внутри контейнера
// открывается showSourceEditWindowForNode — окно то же, отличается адрес.
func showSourceEditWindow(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	parent fyne.Window,
	sourceIndex int,
	shortLabel string,
) {
	showSourceEditWindowAt(presenter, guiState, parent, sourceIndex, wizardmodels.NodeLink{}, shortLabel)
}

// OpenSourceEditorByTag открывает окно правки корневого источника с тегом
// tag (цепочка, сервер). false — источника с таким тегом нет. Вход для
// баннера «цепочка не собрана» главного окна (SPEC 189).
func OpenSourceEditorByTag(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, tag string) bool {
	if presenter == nil || guiState == nil {
		return false
	}
	m := presenter.Model()
	if m == nil {
		return false
	}
	for i := range m.Sources {
		if m.Sources[i].NodeTagOrLabel() == tag {
			showSourceEditWindow(presenter, guiState, guiState.Window, i, m.Sources[i].Label)
			return true
		}
	}
	return false
}

// showSourceEditWindowForNode открывает окно на УЗЕЛ ВНУТРИ контейнера.
//
// Окно одно на обе роли (обкатка: «не должно быть двух окон на одну задачу»):
// узел в папке и узел в корне — одна и та же сущность, различается только
// адрес. Адрес — NodeLink, тот же тип, которым модель уже адресует detour,
// хопы цепочек и членов групп; вторая система координат («индекс контейнера +
// индекс узла») разъехалась бы с ним на первом же переносе узла.
func showSourceEditWindowForNode(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	parent fyne.Window,
	link wizardmodels.NodeLink,
	shortLabel string,
) {
	if presenter == nil {
		return
	}
	idx := wizardbusiness.SourceIndexByLink(presenter.Model(), link)
	if idx < 0 {
		return
	}
	showSourceEditWindowAt(presenter, guiState, parent, idx, link, shortLabel)
}

// showSourceEditWindowAt — общая реализация. Пустой nodeLink означает «окно
// открыто на саму строку sourceIndex», непустой — «на узел в её составе».
func showSourceEditWindowAt(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	parent fyne.Window,
	sourceIndex int,
	nodeLink wizardmodels.NodeLink,
	shortLabel string,
) {
	if presenter == nil {
		return
	}
	// One modal child workflow: finish Outbound Edit or another Source Edit (View slot) first.
	if w := presenter.OpenOutboundEditWindow(); w != nil {
		w.RequestFocus()
		return
	}
	if w := presenter.OpenViewWindow(); w != nil {
		w.RequestFocus()
		return
	}
	presenter.MergeGUIToModel()

	app := fyne.CurrentApp()
	if app == nil {
		return
	}
	m := presenter.Model()
	if m == nil {
		return
	}
	if sourceIndex < 0 || sourceIndex >= len(m.Sources) {
		return
	}

	// Window title — берём полный URL/Label без обрезки; OS title-bar
	// сам ellipsis'ит до доступной ширины (избегаем двойного "...").
	mm := presenter.Model()
	fullTitleSrc := shortLabel
	// Вид источника — ОДНА точка ветвления на всё окно (обкатка: «окно само
	// загружает виджеты в себя в зависимости от kind»).
	//
	// Раньше признаки вычислялись порознь в четырёх местах файла и часть
	// условий формулировалась ВЫЧИТАНИЕМ («не сервер и не цепочка ⇒
	// контейнер»). Так и появилась дыра Д3: подписка с auto-источником
	// делили одну ветку `default`, потому что ни одна их не называла. Новый
	// вид kind обязан назвать себя здесь — и тогда всякое место, которое его
	// не учло, видно сразу, а не достаётся ему по остаточному принципу.
	// Вид — по kind ТОГО, что открыто: у узла контейнера это его собственный
	// kind, а не kind папки, в которой он лежит.
	srcKind := m.Sources[sourceIndex].Kind
	if strings.TrimSpace(nodeLink.Tag) != "" {
		if n := wizardbusiness.NodeByLink(m, nodeLink); n != nil {
			srcKind = n.Kind
		}
	}
	view := sourceViewOf(srcKind)
	isFolderSource := view.isFolder
	// Имя в заголовке — у окна УЗЛА от самого узла, а не от строки: sourceIndex
	// у него указывает на контейнер, и ветки ниже подставили бы имя папки
	// («Source — Folder 1» над формой узла, обкатка заход 3). shortLabel сюда
	// уже приходит от вызывающего — это подпись строки узла.
	if editingNodeTitle := strings.TrimSpace(nodeLink.Tag); editingNodeTitle != "" {
		if n := wizardbusiness.NodeByLink(m, nodeLink); n != nil {
			if t := strings.TrimSpace(n.Tag); t != "" {
				fullTitleSrc = t
			}
		}
	} else if mm != nil && sourceIndex < len(mm.Sources) {
		s := mm.Sources[sourceIndex]
		switch s.Kind {
		case wizardmodels.SourceKindSubscription:
			if s.Meta != nil && strings.TrimSpace(s.Meta.ProfileTitle) != "" {
				fullTitleSrc = s.Meta.ProfileTitle
			} else if s.URL != "" {
				fullTitleSrc = s.URL
			}
		case wizardmodels.SourceKindFolder:
			// SPEC 116 W4 (Д3, критерий A8): у папки нет ни URL, ни
			// ProfileTitle — без своей ветки заголовок падал в default и
			// показывал shortLabel вызывающего. Имя папки живёт в
			// Source.Name (не в Label: папка — контейнер, а не узел).
			if name := strings.TrimSpace(s.Name); name != "" {
				fullTitleSrc = name
			}
		case wizardmodels.SourceKindServer:
			// Подпись, а без неё — тег: у server-источника тег и есть то
			// имя, под которым его знают правила.
			originRaw := ""
			if s.Origin != nil {
				originRaw = s.Origin.Raw
			}
			if name := firstNonEmpty(s.Label, s.Tag, originRaw); name != "" {
				fullTitleSrc = name
			}
		}
	}
	// SPEC 116 W4 (A8): у папки заголовок — «Folder — имя», а не «Source — »:
	// подписи «источник» пользователь для своей папки не выбирал, а вид
	// контейнера в заголовке — единственное место, где он назван словом.
	title := locale.Tf("Source — %s", fullTitleSrc)
	if isFolderSource {
		title = locale.Tf("Folder — %s", fullTitleSrc)
	}
	win := app.NewWindow(title)
	presenter.SetViewWindow(win)
	// Вкладка правил импорта (SPEC 213); nil — окно открыто не на подписку.
	var importRules *importRulesTab
	win.SetOnClosed(func() {
		if importRules != nil {
			importRules.Close()
		}
		fynetooltip.DestroyWindowToolTipLayer(win.Canvas())
		presenter.ClearViewWindow()
		presenter.UpdateChildOverlay()
	})

	// SPEC 117 (Т4): рабочий буфер окна — deep-copy canonical state.Source.
	// Widget'ы мутируют копию; Save записывает её в m.Sources[sourceIndex]
	// целиком (applySourceEditToModel); Cancel закрывает окно без следов.
	// Узел контейнера подаётся форме тем же типом, что и строка корня: Node
	// встроен в Source, поэтому «узел в папке» — это Source, у которого
	// заполнена только узловая часть. Так вся форма (вид, поля, Save)
	// остаётся одной, а различие сводится к тому, ОТКУДА взят буфер и КУДА
	// он вернётся.
	editingNode := strings.TrimSpace(nodeLink.Tag) != ""
	// ownContainer — узел свой: свободный сервер в корне или член папки, не
	// узел подписки (PARSING_PRINCIPLES §10.1, условие контейнера). Правка
	// JSON такого узла делает тело авторским (контракт 1.1.88).
	ownContainer := (!editingNode && m.Sources[sourceIndex].Kind == wizardmodels.SourceKindServer) ||
		(editingNode && m.Sources[sourceIndex].Kind == wizardmodels.SourceKindFolder)
	// Узел подписки правится, но правка живёт до следующего обновления
	// подписки: merge освежает его из тела провайдера (решение владельца
	// 12.12 — правку оставить и предупредить).
	inSubscription := editingNode && m.Sources[sourceIndex].Kind == wizardmodels.SourceKindSubscription
	subscriptionEditNote := func() fyne.CanvasObject {
		l := widget.NewLabel(locale.T("This server comes from a subscription. Edits last until the next subscription update, which replaces it with the provider's version."))
		l.Wrapping = fyne.TextWrapWord
		l.Importance = widget.WarningImportance
		return l
	}
	var scratch wizardmodels.Source
	if editingNode {
		node := wizardbusiness.NodeByLink(m, nodeLink)
		if node == nil {
			return // узел исчез между кликом и открытием — законный исход
		}
		scratch = wizardmodels.Source{Node: cloneCanonicalNode(*node)}
	} else {
		scratch = cloneSource(&m.Sources[sourceIndex])
	}
	// SPEC 118 W3 (фикс ревью, блокер 2): журнал тумблеров включённости,
	// сделанных В ЭТОМ окне (identity → последнее выбранное состояние).
	// На Save он применяется поверх runtime-полей живой записи модели —
	// снимок scratch их не переносит (см. mergeEditedSourceIntoModel).
	enabledEdits := make(map[string]bool)
	// SPEC 112-A: имя узла на момент открытия формы. Переименование меняет
	// ИДЕНТИЧНОСТЬ узла (SPEC 112), а резолв ссылок на сборке строгий — значит
	// на сохранении ссылки на прежнее имя обязаны быть обработаны здесь, а не
	// молча провалиться на следующей сборке. Сравнивается именно исходное
	// значение, а не то, что было в поле секунду назад: nodeTagEntry.OnChanged
	// срабатывает на каждый символ.
	//
	// У окна, открытого на УЗЕЛ контейнера, все три снимка берутся у САМОГО
	// УЗЛА, а не у строки-контейнера: sourceIndex указывает на папку, и
	// прежний код спрашивал у неё и имя, и вид, и форму тегов. Отсюда шли обе
	// поломки — переименование узла папки не гасило ссылок (kind папки ⇒
	// nodeIdentityOwner=false), а диалог «выбор в ядре протухнет» вылезал на
	// КАЖДЫЙ Save (scratch узла тег-политики и свёртки не несёт вовсе, и
	// сравнение с формой папки всегда объявляло различие).
	//
	// Идентификатор контейнера для реестра ссылок — тоже адрес узла
	// (nodeLink.FolderID), а не ULID папки из строки: у корневого узла он пуст
	// по построению, и подмена его чужим ULID увела бы перепись мимо цели.
	var (
		nodeTagAtOpen     string
		containerIDAtOpen string
		nodeIdentityOwner bool
		tagShapeAtOpen    sourceTagShape
	)
	if editingNode {
		nodeTagAtOpen = strings.TrimSpace(scratch.Tag)
		containerIDAtOpen = strings.TrimSpace(nodeLink.FolderID)
		nodeIdentityOwner = scratch.Kind == wizardmodels.SourceKindServer ||
			scratch.Kind == wizardmodels.SourceKindChain
	} else {
		nodeTagAtOpen = strings.TrimSpace(m.Sources[sourceIndex].NodeTagOrLabel())
		containerIDAtOpen = m.Sources[sourceIndex].ID
		// Корневая группа (SPEC 201) — такой же владелец имени: на её тег
		// ссылаются другие группы, цепочки и фильтры Направлений.
		nodeIdentityOwner = m.Sources[sourceIndex].Kind == wizardmodels.SourceKindServer ||
			m.Sources[sourceIndex].Kind == wizardmodels.SourceKindChain ||
			m.Sources[sourceIndex].Kind == wizardmodels.SourceKindAuto
		// SPEC 118 Т8: форма тегов на момент открытия. Правка тег-политики или
		// тега замены переименовывает то, чем адресован ручной выбор в кэше
		// живого ядра (cache.db) — переписать его лаунчер не может и обязан
		// предупредить (features/directions.md §10). У узла контейнера этой
		// формы нет: тег-политика принадлежит папке, и её окно узла не правит.
		tagShapeAtOpen = tagShapeOf(&m.Sources[sourceIndex])
	}
	// srcRef — рабочая копия, если источник ещё существует в модели (список
	// могли перестроить, пока окно открыто); nil — форме больше некого править.
	srcRef := func() *wizardmodels.Source {
		mm := presenter.Model()
		if mm == nil || sourceIndex >= len(mm.Sources) {
			return nil
		}
		return &scratch
	}

	prefixEntry := widget.NewEntry()
	prefixEntry.SetPlaceHolder(locale.T("prefix"))

	originEditing := false
	originTextAtOpen := sourceOriginURI(&scratch)
	// Перерисовка вкладки JSON после успешного Regen: сама вкладка строится
	// ниже, поэтому ссылка объявлена заранее (nil до её сборки — Regen из
	// формы возможен только после того, как окно собрано целиком).
	var refreshJSONAfterOriginRegen func()
	// refreshAWGAfterRegen — перечитывание блока обфускации после пересборки
	// тела. Как и вкладка JSON, блок строится ниже кнопки Regen.
	var refreshAWGAfterRegen func()
	// refreshTailscaleAfterRegen — то же для блока роли Tailscale (SPEC 157).
	var refreshTailscaleAfterRegen func()
	// refreshNodeFormAfterRegen — то же для формы схемы узла (SPEC 167/168).
	var refreshNodeFormAfterRegen func()
	var originBtnRow *fyne.Container
	var setOriginMode func(editing bool)
	var applyOriginEdit func(owner fyne.Window, onApplied func())
	var discardOriginEdit func()

	// SPEC 052 phase 8: URL/URI/Label/Postfix editors живут в Settings tab.
	// URL/Prefix/Postfix — только у подписки; URI/Label — только у server.
	// Все мутации идут через scratch + Source.
	//
	// SPEC 118 W6: поля маски тегов здесь больше нет — маска упразднена
	// классом (тег узла хранится полем Node.Tag, а политика контейнера это
	// ровно префикс с постфиксом). Отключённое поле держать было незачем:
	// показывать управление, которое ничем не управляет, — хуже, чем не
	// показывать его вовсе.
	urlEntry := widget.NewEntry()
	urlEntry.SetPlaceHolder("https://example.com/sub") // l10n-exempt: sample URL

	// Блок идентификации подписки (UA + HWID) — свой файл: он объёмный, и в
	// форме ему место одной строкой (source_identity_block.go).
	identityBlock := newSourceIdentityBlock(srcRef)

	// MultiLine, а не однострочный Entry: происхождением узла бывает не
	// только ссылка в строку, но и блок wg-quick на два десятка строк
	// (SPEC 119) — в однострочном поле он показывался обрезанным и не
	// правился.
	uriEntry := widget.NewMultiLineEntry()
	uriEntry.Wrapping = fyne.TextWrapBreak
	uriEntry.SetPlaceHolder("vless://uuid@host:443?...#tokyo") // l10n-exempt: sample URI

	// SPEC 116 W4: имя папки. Отдельное поле от Label намеренно — имя
	// контейнера живёт в Source.Name (sources_v7.go), ссылок на него нет, и
	// переименование папки ничего не рвёт: тег-политика и сырые теги узлов
	// от имени не зависят.
	nameEntry := widget.NewEntry()
	nameEntry.SetPlaceHolder(locale.T("folder name"))

	// Тег узла — отдельным полем от подписи: на него ссылаются фильтры
	// Направлений, позиции цепочек и правила, поэтому переименование в
	// списке его менять не должно (прежде Label работал и подписью, и
	// тегом сразу — «force tag = label»).
	nodeTagEntry := widget.NewEntry()
	nodeTagEntry.SetPlaceHolder(locale.T("node tag (referenced by rules and filters)"))

	postfixEntry := widget.NewEntry()
	postfixEntry.SetPlaceHolder(locale.T("postfix"))

	// SPEC 108: одна галка вместо прежних четырёх (`Local auto`,
	// `Local select`, `Exclude from global`, `Expose tags`), из восьми
	// комбинаций которых осмысленной была ровно одна. Галка отвечает на
	// «сворачивать ли»; чем именно заменить узлы — на вкладке «Группа».
	var afterSync func()

	// SPEC 116 W4: свёртка одинаково устроена у подписки и у папки, но
	// называть папку подпиской нельзя — подпись у галки своя, механика та же.
	foldCheckKey := "Fold this subscription into a group" // l10n-key
	if isFolderSource {
		foldCheckKey = "Fold this folder into a group" // l10n-key
	}
	foldCheck := ttwidget.NewCheck(locale.T(foldCheckKey), nil)
	foldCheck.SetToolTip(locale.T("Its nodes are replaced by a single entry in the directions list. Pick what to fold into on the Group tab."))

	// Вкладка «Группа»: во что именно сворачивать. Отдельно от галки
	// намеренно (S2) — галка отвечает на «сворачивать ли», а расклад с его
	// настройками автогруппы в один чекбокс не помещается.
	var applyFoldFromForm func()
	// Пересборка набора вкладок: вкладка «Группа» появляется и исчезает
	// вместе с галкой. Объявлена заранее — сами вкладки строятся ниже.
	var syncFoldTabVisible func()
	foldTabBody := newReplaceTab(presenter.Model(), sourceIndex, func() { applyFoldFromForm() })

	// SPEC 110: форма цепочки. Существует только у источника-цепочки, где
	// заменяет собой всё остальное: ни URL, ни URI, ни свёртки у неё нет.
	isChainSource := view.isChain
	var chainTabBody *chainForm
	if isChainSource {
		selfTag := m.Sources[sourceIndex].NodeTagOrLabel()
		cands := collectChainHopCandidates(presenter.Model(), selfTag)
		detoured, nodeTypes := chainNodeFlags(presenter.Model())
		unsupported := ""
		if supported, reason := config.ChainSupportedByCore(); !supported {
			unsupported = reason
		}
		chainTabBody = newChainForm(nil, cands, detoured, nodeTypes, unsupported, func() {
			if p := srcRef(); p != nil {
				applyChainFormToSource(p, chainTabBody.Collect(), chainTabBody.CollectLinks())
				// Форма правит ТЕГ узла цепочки — он живёт в Node.Tag копии.
				// Подпись (Label) при этом не трогается — на тег ссылаются
				// фильтры и позиции других цепочек. Пустое поле применяется
				// на Save (см. saveBtn): посимвольный OnChanged не должен
				// стирать тег на полпути ввода.
				if tag := chainTabBody.Tag(); tag != "" {
					p.Tag = tag
				}
			}
			// SPEC 117: правка буферизуется в копии — модель не менялась,
			// помечать состояние изменённым будет Save.
		})
		// Content() создаёт виджеты, Load() их наполняет — порядок
		// обязателен: загрузка в несозданную форму молча потеряла бы
		// настройки.
		chainTabBody.graph = func() ([]string, []string) {
			mm := presenter.Model()
			if mm == nil {
				return nil, nil
			}
			return mm.GeneratedOutbounds, mm.GeneratedEndpoints
		}
		chainTabBody.built = chainTabBody.Content()
		chainTabBody.nodesKnown = chainNodesKnown(presenter.Model())
		chainTabBody.SetReferencedBy(chainReferencedBy(presenter.Model()))
		chainTabBody.SetTag(scratch.NodeTagOrLabel())
		// Загружаем из РАБОЧЕЙ копии: форма и дальше живёт на буфере, а не
		// на записи модели (Cancel — без следов, риск Р4).
		chainTabBody.Load(chainFormSettings(&scratch), chainFormHops(&scratch))
		// Владелец диалогов формы — это окно, а не главное: пикер позиции
		// иначе всплыл бы за окном правки.
		chainTabBody.parent = win
		// Кэш узлов мог быть ещё не разобран — тогда позиции показаны как
		// «загружается». Досчитываем в фоне: окно не должно ждать разбора
		// всех подписок, но и оставлять пользователя перед списком без
		// видов нельзя.
		if !chainTabBody.nodesKnown {
			go func() {
				mm := presenter.Model()
				if _, err := wizardbusiness.RebuildNodePool(mm); err != nil {
					return
				}
				cands := collectChainHopCandidates(mm, selfTag)
				detoured, types := chainNodeFlags(mm)
				fyne.Do(func() {
					chainTabBody.SetCandidates(cands, detoured, types, chainNodesKnown(mm))
				})
			}()
		}
	}

	// SPEC 201: форма ручной авто-группы — у КОРНЕВОГО узла-группы. Группа
	// внутри подписки принадлежит провайдеру: её состав окно не правит.
	var groupTabBody *groupForm
	if view.isAuto && !editingNode {
		selfTag := m.Sources[sourceIndex].NodeTagOrLabel()
		groupTabBody = newGroupForm(presenter.Model(),
			collectGroupMemberCandidates(presenter.Model(), selfTag), func() {
				// SPEC 117: правка буферизуется в копии, модель правит Save.
				if p := srcRef(); p != nil {
					p.Group = groupTabBody.Collect()
					if tag := groupTabBody.Tag(); tag != "" {
						p.Tag = tag
					}
				}
			})
		groupTabBody.Build()
		groupTabBody.nodesKnown = chainNodesKnown(presenter.Model())
		groupTabBody.Load(scratch.NodeTagOrLabel(), scratch.Group)
		groupTabBody.parent = win
		if !groupTabBody.nodesKnown {
			go func() {
				mm := presenter.Model()
				if _, err := wizardbusiness.RebuildNodePool(mm); err != nil {
					return
				}
				cands := collectGroupMemberCandidates(mm, selfTag)
				fyne.Do(func() {
					groupTabBody.SetCandidates(cands, chainNodesKnown(mm))
				})
			}()
		}
	}

	applyFoldFromForm = func() {
		p := srcRef()
		if p == nil {
			return
		}
		if !foldCheck.Checked {
			p.Replace = nil
		} else {
			p.Replace = foldTabBody.Collect(defaultReplaceTag(p, sourceIndex))
		}
		foldTabBody.updateTagsHint()
		if syncFoldTabVisible != nil {
			syncFoldTabVisible()
		}
		// SPEC 117: правка буферизуется в копии до Save — модель не трогаем,
		// обновляем только зависимые вкладки самого окна.
		if afterSync != nil {
			afterSync()
		}
	}

	// syncFoldFormFromModel — форма из рабочей копии. Обработчик галки
	// ставится ПОСЛЕ SetChecked: иначе programmatic установка вызвала бы
	// OnChanged, тот — запись в копию и перестроение формы (ловушка SPEC 104).
	syncFoldFormFromModel := func(p *wizardmodels.Source) {
		if p == nil {
			return
		}
		foldCheck.OnChanged = nil
		foldCheck.SetChecked(p.Replace != nil)
		foldCheck.OnChanged = func(bool) { applyFoldFromForm() }
		foldTabBody.Load(p.Replace, defaultReplaceTag(p, sourceIndex))
	}

	// SPEC 077 + SPEC 101 (ключ — SPEC 112): detour (proxy-chain) picker —
	// works for both server and subscription. A group option sets
	// scratch.DetourTag (stamped as-is); a "» node" option sets
	// scratch.DetourNodeTag (looked up by that tag at generation time).
	// The two are mutually exclusive.
	// rebuildSettingsAfterDetour — пересборка раскладки Settings после смены
	// detour. Объявлена заранее: сама раскладка строится ниже, а обработчик
	// выбора — выше неё.
	var rebuildSettingsAfterDetour func()
	// clearAWGAfterDetour — снятие обфускации с узла при назначении detour.
	// Объявлено заранее по той же причине, что и пересборка раскладки.
	var clearAWGAfterDetour func()

	detourNone := locale.T("(none — direct)")
	detourSelect := newDetourTreePicker(win, detourNone)
	detourSelect.Title = locale.T("Detour server (chain)")
	detourHint := widget.NewLabel(locale.T(sourceDetourHintText))
	detourHint.Wrapping = fyne.TextWrapWord
	detourChoices := map[string]wizardbusiness.DetourChoice{}
	detourOnChanged := func(sel string) {
		p := srcRef()
		if p == nil {
			return
		}
		// zero value для "" / detourNone → detour снимается.
		choice := detourChoices[sel]
		// SPEC 118: в состояние едет ОДНА ссылка (NodeLink) — либо корневой
		// финальный тег, либо пара «id папки + сырой тег узла». Финальный
		// конфиговый тег узла папки здесь не хранится: он вычисляется на
		// сборке и протух бы от правки тег-политики папки.
		if choice.Link == nil {
			p.Detour = nil
		} else {
			link := *choice.Link
			p.Detour = &link
		}
		// SPEC 117: выбор буферизуется в копии до Save.
		//
		// Обфускация и detour несовместимы: узел, который ходит через чужой
		// outbound, своего транспорта не поднимает — junk-датаграммы и
		// маскировка ему не с чем применять. Поэтому назначенный detour не
		// просто ПРЯЧЕТ блок, а снимает поля с тела: спрятанная, но живая в
		// конфиге обфускация — ровно тот случай, когда форма показывает одно,
		// а ядро получает другое.
		if p.Detour != nil && clearAWGAfterDetour != nil {
			clearAWGAfterDetour()
		}
		// Раскладку пересобираем: блок обфускации виден только без detour, и
		// без пересборки он остался бы на экране у узла, которому только что
		// назначили выход через чужой outbound.
		if rebuildSettingsAfterDetour != nil {
			rebuildSettingsAfterDetour()
		}
	}
	detourSelect.OnChanged = detourOnChanged
	refreshDetourOptions := func() {
		// Узел контейнера — свой носитель (адрес «папка + тег»): по нему
		// пикер исключает сам узел и ищет кольца (у scratch узла ID нет).
		var (
			opts    []string
			sel     string
			choices map[string]wizardbusiness.DetourChoice
		)
		if editingNode {
			var node *wizardmodels.Node
			if p := srcRef(); p != nil {
				node = &p.Node
			}
			opts, sel, choices = wizardbusiness.DetourOptionsForNode(presenter.Model(), node, containerIDAtOpen, nodeTagAtOpen, detourNone)
		} else {
			opts, sel, choices = wizardbusiness.DetourOptionsWithNodes(presenter.Model(), srcRef(), detourNone)
		}
		detourChoices = choices
		detourSelect.SetOptions(opts, sel, choices) // onChanged не зовётся
	}

	// tagSpec* — правка prefix/postfix рабочей копии. TagPolicy живёт
	// указателем и создаётся лениво; оба поля пустые → nil (та же
	// нормализация, что раньше делал полевой маппинг на Save).
	//
	// SPEC 118 W5: маски тегов больше нет — тег узла хранится полем
	// (Node.Tag), а политика контейнера это ровно префикс с постфиксом.
	setTagSpecField := func(set func(*wizardmodels.TagPolicy)) {
		p := srcRef()
		if p == nil {
			return
		}
		if p.TagPolicy == nil {
			p.TagPolicy = &wizardmodels.TagPolicy{}
		}
		set(p.TagPolicy)
		if p.TagPolicy.Prefix == "" && p.TagPolicy.Postfix == "" {
			p.TagPolicy = nil
		}
	}
	tagSpecOf := func(p *wizardmodels.Source) wizardmodels.TagPolicy {
		if p == nil || p.TagPolicy == nil {
			return wizardmodels.TagPolicy{}
		}
		return *p.TagPolicy
	}

	syncFormFromModel := func() {
		p := srcRef()
		if p == nil {
			return
		}
		urlEntry.SetText(p.URL)
		identityBlock.syncFromModel(p, currentIdentityDefaults(m.DataDir))
		ts := tagSpecOf(p)
		prefixEntry.SetText(ts.Prefix)
		postfixEntry.SetText(ts.Postfix)
		// URI / Label / тег узла — для server-type; всё из рабочей копии.
		//
		// ПОРЯДОК ВАЖЕН: сначала снять сторожа отката, потом писать текст.
		// В режиме чтения OnChanged возвращает поле к запомненному `frozen`, а
		// запомнен он был ПУСТЫМ (setOriginMode(false) отрабатывает при сборке
		// окна, когда форма ещё не заполнена). При обратном порядке SetText
		// поднимал этот же OnChanged и откатывал исходник к пустоте — узел с
		// живым origin показывал плейсхолдер (обкатка заход 3: «Origin не
		// доступен, нет источника»).
		uriEntry.OnChanged = nil
		uriEntry.SetText(sourceOriginURI(p))
		if setOriginMode != nil {
			originTextAtOpen = uriEntry.Text
			setOriginMode(originEditing)
		}
		nameEntry.SetText(p.Name)
		nodeTagEntry.SetText(p.NodeTagOrLabel())
		syncFoldFormFromModel(p)
		refreshDetourOptions()
		if afterSync != nil {
			afterSync()
		}
	}

	urlEntry.OnChanged = func(s string) {
		p := srcRef()
		if p == nil {
			return
		}
		p.URL = strings.TrimSpace(s)
	}

	// Обработчик uriEntry ставится РЕЖИМОМ блока Origin (setOriginMode ниже):
	// по умолчанию поле только читается, правка включается кнопкой Edit.
	// Безусловный OnChanged здесь означал бы, что исходник правится всегда —
	// а случайный символ в нём это сломанный узел на следующем Regen.

	// SPEC 116 W4: имя контейнера. Пишется только у папки — normalizeSourceShape
	// отбрасывает Name у узловых kind'ов (server/chain/auto) с warning, а имя
	// подписки приезжает из её метаданных, и правка формы там была бы затёрта
	// первым же fetch'ем. Как и остальные поля, буферизуется до Save.
	nameEntry.OnChanged = func(s string) {
		p := srcRef()
		if p == nil || p.Kind != wizardmodels.SourceKindFolder {
			return
		}
		p.Name = strings.TrimSpace(s)
	}

	nodeTagEntry.OnChanged = func(s string) {
		p := srcRef()
		// Поле именует УЗЕЛ и есть только у источников-владельцев
		// идентичности (server/chain); у подписки NodeTag не используется,
		// и programmatic SetText не должен его затрагивать.
		if p == nil || (p.Kind != wizardmodels.SourceKindServer && p.Kind != wizardmodels.SourceKindChain) {
			return
		}
		// SPEC 113-E: правка тега БУФЕРИЗУЕТСЯ в рабочей копии, как и
		// остальные поля формы, и доезжает до модели только на Save.
		//
		// Идентичность узла = его тег (SPEC 112), поэтому посимвольная запись
		// в модель означала бы смену идентичности БЕЗ сопутствующего сброса
		// ссылок — тот делается только на Save; Cancel обязан не оставлять
		// следов.
		p.Tag = strings.TrimSpace(s)
	}

	prefixEntry.OnChanged = func(s string) {
		p := srcRef()
		if p == nil {
			return
		}
		setTagSpecField(func(t *wizardmodels.TagPolicy) { t.Prefix = strings.TrimSpace(s) })
		// Тег ЗАМЕНЫ теперь явный (replace.tag) и от префикса не зависит:
		// обновляем только подсказку, чтобы она не отставала от формы.
		if p.Replace != nil {
			foldTabBody.updateTagsHint()
		}
	}

	postfixEntry.OnChanged = func(s string) {
		setTagSpecField(func(t *wizardmodels.TagPolicy) { t.Postfix = strings.TrimSpace(s) })
	}

	// SPEC 052 phase 8: Settings tab type-conditional. Subscription и server
	// показывают разные блоки полей.
	//
	// SPEC 116 W4 (дыра Д3): развилка перестала быть бинарной. Прежнее
	// «не server ⇒ подписка» показывало папке поле «Subscription URL» и
	// оставляло её без единственной своей настройки — имени. Веток три, и
	// новый вид контейнера обязан заводить свою, а не доставаться ветке
	// подписки по остаточному принципу.
	settingsContent := container.NewVBox()
	if inSubscription {
		settingsContent.Add(subscriptionEditNote())
		if trail := importRulesTrail(&scratch.Node); trail != nil {
			settingsContent.Add(trail)
		}
	}
	// tagPolicyBlock — общий для контейнеров блок «префикс/постфикс +
	// подсказка переменных». Он одинаков у подписки и папки по построению:
	// тег-политика — свойство контейнера, а не источника состава.
	tagPolicyBlock := func() {
		settingsContent.Add(widget.NewLabel(locale.T("Tag prefix")))
		settingsContent.Add(prefixEntry)
		settingsContent.Add(widget.NewLabel(locale.T("Tag postfix")))
		settingsContent.Add(postfixEntry)
		// Список переменных — прямо под полями, а не за иконкой «?» и
		// не в доках: их семь, они конкретны, и без них поля префикса —
		// пустое приглашение угадывать. Подсказка одна на оба поля:
		// переменные работают в обоих.
		tagVarsHint := widget.NewLabel(locale.T(sourceTagVarsHintText))
		tagVarsHint.Wrapping = fyne.TextWrapWord
		// Обычным цветом, не приглушённым: в тёмной теме LowImportance почти
		// не читался (жалоба владельца 11.12.2026).
		settingsContent.Add(tagVarsHint)
	}
	// --- Origin: чтение по умолчанию, правка по кнопке ----------------------
	//
	// Исходник — то, ИЗ ЧЕГО собран узел, и случайный символ в нём означает
	// сломанный узел на следующем Regen. Поэтому поле открыто на чтение, а
	// правка включается явно: Edit → правишь → Regen пересобирает тело из
	// нового текста.
	//
	// Regen меняет только БУФЕР окна (scratch): в модель всё уходит на Save,
	// как и любая другая правка формы. Cancel окна отменяет и это.

	originCopyBtn := widget.NewButton(locale.T("Copy"), func() {
		// Тела узла тут нет: поле правится руками, и в буфер уходит ИМЕННО
		// набранный текст, а не то, из чего собран scratch. Признак «несёт
		// приватный ключ» считаем по самой строке — разбором тем же
		// парсером (нечитаемая строка тела не имеет, диалога нет).
		uri := uriEntry.Text
		fynewidget.ConfirmShareURISecretCopy(win, subscription.ShareURITextCarriesPrivateKey(uri), uri)
	})
	originEditBtn := widget.NewButton(locale.T("Edit"), func() {
		setOriginMode(true)
	})
	discardOriginEdit = func() {
		// Возврат к тексту, с которым вошли в режим правки: набранное
		// отменяется целиком, узел не трогался — Regen ещё не звали.
		uriEntry.SetText(originTextAtOpen)
		setSourceOriginURI(&scratch, originTextAtOpen)
		setOriginMode(false)
	}
	originCancelBtn := widget.NewButton(locale.T("Cancel"), func() {
		discardOriginEdit()
	})
	// applyOriginEdit — Regen поля Origin. onApplied (может быть nil) — только
	// при успехе, как у applyJSONEdit; owner — окно для сообщений после успеха.
	applyOriginEdit = func(owner fyne.Window, onApplied func()) {
		raw := strings.TrimSpace(uriEntry.Text)
		if raw == "" {
			dialog.ShowError(errors.New(locale.T("Origin is empty.")), win)
			return
		}
		hadSubURL := scratch.Origin != nil && scratch.Origin.SubURL != ""
		if err := regenServerBodyFromRawText(&scratch.Node, raw); err != nil {
			// ОСТАЁМСЯ в режиме правки: набранное не выбрасывается, иначе
			// пользователь потеряет текст из-за одной опечатки.
			dialog.ShowError(errors.New(locale.Tf(
				"Origin does not unpack: %s. You can write the outbound JSON by hand and press Apply.",
				err.Error())), win)
			return
		}
		if dereferenceEditedSourceNode(&scratch) || hadSubURL {
			notifyNodeDereferenced(owner, scratch.NodeTagOrLabel())
		}
		// Тело пересобрано — вкладка JSON обязана показать новое.
		if refreshJSONAfterOriginRegen != nil {
			refreshJSONAfterOriginRegen()
		}
		// И блок обфускации тоже: новое тело могло приехать с полями AWG из
		// ссылки — или, наоборот, без них. Форма обязана показывать то, что
		// в узле сейчас, а не то, что было до пересборки.
		if refreshAWGAfterRegen != nil {
			refreshAWGAfterRegen()
		}
		if refreshTailscaleAfterRegen != nil {
			refreshTailscaleAfterRegen()
		}
		if refreshNodeFormAfterRegen != nil {
			refreshNodeFormAfterRegen()
		}
		originTextAtOpen = raw
		setOriginMode(false)
		// Вид происхождения мог смениться (ссылка → JSON): подпись поля и
		// пометка «origin ignored at build time» считаются при раскладке.
		if rebuildSettingsAfterDetour != nil {
			rebuildSettingsAfterDetour()
		}
		if onApplied != nil {
			onApplied()
		}
	}
	originRegenBtn := widget.NewButton(locale.T("Regen"), func() {
		applyOriginEdit(win, nil)
	})
	originRegenBtn.Importance = widget.HighImportance

	setOriginMode = func(editing bool) {
		originEditing = editing
		if editing {
			uriEntry.OnChanged = func(s string) {
				p := srcRef()
				if p == nil {
					return
				}
				setSourceOriginURI(p, strings.TrimSpace(s))
			}
			originBtnRow.Objects = []fyne.CanvasObject{originCopyBtn, originCancelBtn, originRegenBtn}
		} else {
			// Ввод откатывается, а не Disable(): на macOS выключенный Entry
			// красит текст цветом фона, а исходник обязан читаться и
			// копироваться (та же ловушка, что у read-only полей Overview).
			frozen := uriEntry.Text
			uriEntry.OnChanged = func(s string) {
				if s != frozen {
					uriEntry.SetText(frozen)
				}
			}
			originBtnRow.Objects = []fyne.CanvasObject{originCopyBtn, originEditBtn}
		}
		originBtnRow.Refresh()
	}
	originBtnRow = container.NewHBox(originCopyBtn, originEditBtn)
	// Стартуем в чтении: правка — осознанное действие.
	setOriginMode(false)
	_ = originEditing

	detourBlock := func() {
		settingsContent.Add(widget.NewLabel(locale.T("Detour server (chain)")))
		settingsContent.Add(detourSelect.Widget())
		settingsContent.Add(detourHint)
	}

	// Блок обфускации AmneziaWG (source_awg_edit.go). Живёт СРАЗУ ПОСЛЕ
	// detour и только когда detour не выбран: узел, ходящий через чужой
	// outbound, свой транспорт не поднимает — обфусцировать в нём нечего, и
	// показывать поля, которые ни на что не влияют, значит врать.
	//
	// Запись идёт в тело рабочей копии, как и все правки этого окна, поэтому
	// после неё нужно ровно то же, что после Regen происхождения: перерисовать
	// вкладку JSON и пометить состояние изменённым.
	bodySettled := append(json.RawMessage(nil), scratch.Body...)
	//
	// afterFormWrite — общий хвост записи тела ЛЮБОЙ формой окна (схема узла,
	// обфускация, роль Tailscale, снятие обфускации при detour). Правка своего
	// узла — новый источник (решение владельца 12.12, «всегда полная замена»):
	// исходник заменяется записанным телом, и «Regen from raw» даёт ровно
	// отредактированное, а не прежние значения ссылки или INI. Узел папки,
	// залитый из подписки, при этом от неё отвязывается — иначе следующая
	// заливка переписала бы правку.
	//
	// Исходник меняется, только когда форма действительно сменила тело
	// (bodySettled — тело, которое окно видело последним: при открытии, после
	// Apply/Regen и прошлой записи формой). Записи без изменений — повторный
	// коммит формы, настройки записи Tailscale мимо тела — исходник не
	// трогают: иначе открытие окна или галочка вне тела превращали бы ссылку
	// в JSON, а набранный с комментариями текст — в голое тело.
	afterFormWrite := func() {
		if sourceAfterFormWrite(&scratch.Node, bodySettled, ownContainer) {
			notifyNodeDereferenced(win, scratch.NodeTagOrLabel())
		}
		bodySettled = append(json.RawMessage(nil), scratch.Body...)
		if refreshJSONAfterOriginRegen != nil {
			refreshJSONAfterOriginRegen()
		}
		// Поле Origin обязано показать новый исходник, иначе Edit → Regen
		// вернул бы прежнее. Только в режиме чтения — набранное в режиме
		// правки не трогаем.
		if !originEditing {
			if raw := sourceOriginURI(&scratch); raw != uriEntry.Text {
				uriEntry.OnChanged = nil
				uriEntry.SetText(raw)
				originTextAtOpen = raw
				setOriginMode(false)
			}
		}
		presenter.MarkAsChanged()
	}
	awgUI := newAWGBlock(func() *wizardmodels.Node { return &scratch.Node }, win, afterFormWrite)
	awgUI.load(&scratch.Node)
	refreshAWGAfterRegen = func() { awgUI.load(&scratch.Node) }
	// Блок роли Tailscale (source_tailscale_edit.go, SPEC 157). В отличие от
	// обфускации detour ему не мешает: выход в tailnet — свойство самого
	// узла, а не его транспорта.
	tsUI := newTailscaleBlock(func() *wizardmodels.Node { return &scratch.Node }, win, presenter.Model().Target.IsRemote(), func() ([]corestate.TaildropPeer, bool) {
		return presenter.TaildropDoubleCopyChoices(
			wizardbusiness.TailscaleNodeFinalTag(presenter.Model(), containerIDAtOpen, nodeTagAtOpen))
	}, afterFormWrite)
	tsUI.load(&scratch.Node)
	refreshTailscaleAfterRegen = func() { tsUI.load(&scratch.Node) }
	// Форма схемы узла (source_form_edit.go, SPEC 167/168): те же поля, что
	// у конструктора Add server. Блок строится на схему тела при первом
	// показе — Regen может сменить схему узла. После записи — то же, что у
	// блока Tailscale: JSON, поле Origin узла-тела, пометка изменений.
	formUIs := map[string]*nodeFormBlock{}
	formUIFor := func(scheme string) *nodeFormBlock {
		if scheme == "" {
			return nil
		}
		if ui, ok := formUIs[scheme]; ok {
			return ui
		}
		ui := newNodeFormBlock(scheme, func() *wizardmodels.Node { return &scratch.Node }, afterFormWrite)
		formUIs[scheme] = ui
		return ui
	}
	refreshNodeFormAfterRegen = func() {
		if ui := formUIFor(nodeFormEditableNode(&scratch.Node)); ui != nil {
			ui.load(&scratch.Node)
		}
	}
	clearAWGAfterDetour = func() {
		if !awgEditableNode(&scratch.Node) {
			return
		}
		if !readAWGSettings(&scratch.Node).Enabled {
			return // обфускации и не было — тело не трогаем
		}
		if err := clearAWGSettings(&scratch.Node); err != nil {
			debuglog.WarnLog("AWG: clear on detour set: %v", err)
			return
		}
		awgUI.load(&scratch.Node)
		afterFormWrite()
	}

	// awgConflictsWithDetour — у узла есть И detour, И живые поля обфускации.
	// Состояние противоречивое: транспорт узел не поднимает, а поля в теле
	// лежат и едут в конфиг.
	awgConflictsWithDetour := func() bool {
		p := srcRef()
		if p == nil || p.Detour == nil || !awgEditableNode(&scratch.Node) {
			return false
		}
		return readAWGSettings(&scratch.Node).Enabled
	}

	// awgVisibleFor — показывать ли блок: тело WireGuard и отсутствие detour.
	awgVisibleFor := func() bool {
		p := srcRef()
		if p == nil || p.Detour != nil {
			return false
		}
		return awgEditableNode(&scratch.Node)
	}
	rebuildSettingsLayout := func() {
		settingsContent.Objects = settingsContent.Objects[:0]
		// Вид — ОБЩИЙ для всего окна (`view`), а не пересчитанный по строке
		// sourceIndex. Пересчёт здесь был багом: когда окно открыто на УЗЕЛ
		// внутри папки, sourceIndex указывает на папку, и форма показывала
		// «Folder name» + тег-политику + «Fold this subscription» вместо
		// полей узла — при том, что заголовок и вкладки уже считались по
		// настоящему виду узла (обкатка заход 3).
		//
		// Ветвление по ВИДУ, где каждый называет себя сам. Ветки `default`
		// с чужим содержимым здесь быть не должно: именно она (подписка +
		// auto в одной) и была дырой Д3.
		switch v := view; {
		case v.isFolder:
			// Папка (SPEC 116, критерий A8): имя + тег-политика + свёртка +
			// detour. Ни URL, ни интервала обновления, ни max_nodes, ни
			// skip[] — состав папки принадлежит пользователю, сети за ним
			// нет, и показывать настройки закачки, которой не будет, значит
			// обещать несуществующее поведение.
			settingsContent.Add(widget.NewLabel(locale.T("Folder name")))
			settingsContent.Add(nameEntry)
			settingsContent.Add(widget.NewSeparator())
			tagPolicyBlock()
			settingsContent.Add(widget.NewSeparator())
			settingsContent.Add(foldCheck)
			settingsContent.Add(widget.NewSeparator())
			detourBlock()

		case v.isServer:
			// Узел-сервер. Порядок блоков — Tag, Detour, Origin: сперва кто
			// это, потом через кого ходит, и только потом длинный исходник.
			//
			// Поля Label нет (обкатка заход 3): у узла имя — его ТЕГ, а Label
			// остался legacy-входом миграции (v6→v7 переносил его в Name/Tag) и
			// новой записи не получает. Второе имя рядом с тегом только путало:
			// правишь подпись — а в конфиге и в ссылках стоит тег.
			settingsContent.Add(widget.NewLabel(locale.T("Node tag")))
			settingsContent.Add(nodeTagEntry)
			settingsContent.Add(widget.NewSeparator())
			detourBlock()
			// LxBox §578: исключение узла Tailscale из пресета `tailscale`
			// (#filter читает skip_tailscale_presets).
			if blk := skipPresetsBlock(m, nodeLink, &scratch.Node); blk != nil {
				settingsContent.Add(widget.NewSeparator())
				settingsContent.Add(blk)
			}
			// SPEC 180: в туннель идут только его собственные сети (own_routes).
			if blk := tunnelRoutesBlock(m, nodeLink, &scratch.Node); blk != nil {
				settingsContent.Add(widget.NewSeparator())
				settingsContent.Add(blk)
			}
			// SPEC 170: что пиру клиентского туннеля разрешено (allow_*).
			if blk := tunnelAccessBlock(m, nodeLink, &scratch.Node); blk != nil {
				settingsContent.Add(widget.NewSeparator())
				settingsContent.Add(blk)
			}
			if tailscaleEditableNode(&scratch.Node) {
				settingsContent.Add(widget.NewSeparator())
				tsUI.load(&scratch.Node)
				settingsContent.Add(tsUI.content)
			}
			if formUI := formUIFor(nodeFormEditableNode(&scratch.Node)); formUI != nil {
				settingsContent.Add(widget.NewSeparator())
				formUI.load(&scratch.Node)
				settingsContent.Add(formUI.content)
			}
			if awgVisibleFor() {
				settingsContent.Add(widget.NewSeparator())
				awgUI.load(&scratch.Node)
				settingsContent.Add(awgUI.content)
			} else if awgConflictsWithDetour() {
				// Узел приехал С обфускацией И с detour — так бывает у ссылки
				// от провайдера или у состояния, собранного до этой формы.
				// Молчать нельзя: блок мы не показываем, а поля живут в теле и
				// уедут в конфиг. Спрашиваем прямо, не снимая ничего сами:
				// detour пользователь выбирал осознанно, и отменять его выбор
				// открытием окна — не наше дело.
				settingsContent.Add(widget.NewSeparator())
				settingsContent.Add(awgDetourConflictNote())
			}
			settingsContent.Add(widget.NewSeparator())
			// Подпись по виду происхождения: «Server URI» над блоком
			// wg-quick врала бы про природу текста (SPEC 119). Над JSON она
			// врёт так же: у узла, рождённого объектом (вставленный конфиг,
			// конструктор Tailscale — share-URI у него не бывает вовсе),
			// в поле лежит не URI, и «Regen from raw» пересобирает узел
			// именно из него.
			uriLabel := locale.T("Server URI")
			if scratch.Origin != nil {
				switch scratch.Origin.Kind {
				case wizardmodels.OriginKindWGIni:
					uriLabel = locale.T("Origin (wg-quick config)")
				case wizardmodels.OriginKindSingbox:
					uriLabel = locale.T("Origin (raw JSON)")
				case wizardmodels.OriginKindXray:
					uriLabel = locale.T("Origin (Xray JSON)")
				}
			}
			// Заголовок и кнопки — ОДНОЙ строкой: Origin занимает всю
			// оставшуюся высоту, и кнопки под ним уезжали бы за прокрутку.
			settingsContent.Add(container.NewBorder(nil, nil,
				widget.NewLabel(uriLabel), originBtnRow, nil))
			// Минимальная высота поля: внутри VBox виджет получает ровно свой
			// MinSize, а у MultiLineEntry это одна строка — блок wg-quick
			// показывался бы в один-два ряда.
			uriSizeRect := canvas.NewRectangle(color.Transparent)
			uriSizeRect.SetMinSize(fyne.NewSize(0, uriEntryMinHeightFor(&scratch)))
			settingsContent.Add(container.NewStack(uriSizeRect, uriEntry))
			// Ручной config_json переопределяет происхождение — без пометки
			// правка «молча не работает» и путает. Текст говорит «origin», а
			// не «URI»: у JSON-узла в поле выше лежит объект, и звать его URI
			// значило бы повторить ту же ложь, что и подпись поля.
			if scratch.Origin != nil && scratch.Origin.IsJSON() {
				manualNote := widget.NewLabel(locale.T("A manual config_json is set — the origin above is ignored at build time (see the JSON tab). Regen from raw rebuilds the node from it."))
				manualNote.Wrapping = fyne.TextWrapWord
				manualNote.Importance = widget.LowImportance
				settingsContent.Add(manualNote)
			}

		case v.isAuto:
			// Провайдерская группа / автовыбор. Своей формы у неё нет: тела
			// не существует типом (весь узел описан Group), URL и свёртки
			// тоже. Остаются тег и detour — то, что у группы есть.
			//
			// До ревизии ветки auto не было вовсе, и она молча доставалась
			// подписке: пользователь видел поле «Subscription URL» у группы,
			// которая ничего не качает (дыра Д3).
			settingsContent.Add(widget.NewLabel(locale.T("Node tag")))
			settingsContent.Add(nodeTagEntry)
			settingsContent.Add(widget.NewSeparator())
			detourBlock()

		case v.isUnsupport:
			// Неразобранная запись: тела нет, править нечего. Показываем то,
			// что о ней известно, — тег и исходник; Detour ей неприменим
			// типом (features/sources.md §Unsupported).
			settingsContent.Add(widget.NewLabel(locale.T("Node tag")))
			settingsContent.Add(nodeTagEntry)
			settingsContent.Add(widget.NewSeparator())
			settingsContent.Add(widget.NewLabel(locale.T("Origin")))
			uriSizeRect := canvas.NewRectangle(color.Transparent)
			uriSizeRect.SetMinSize(fyne.NewSize(0, uriEntryMinHeightFor(&scratch)))
			settingsContent.Add(container.NewStack(uriSizeRect, uriEntry))

		case v.isSub:
			// Подписка: URL + Tag prefix/postfix + свёртка + Detour.
			settingsContent.Add(widget.NewLabel(locale.T("Subscription URL")))
			settingsContent.Add(urlEntry)
			settingsContent.Add(widget.NewSeparator())
			settingsContent.Add(sectionHeader(locale.T("Subscription identification")))
			settingsContent.Add(identityBlock.content)
			settingsContent.Add(widget.NewSeparator())
			tagPolicyBlock()
			settingsContent.Add(widget.NewSeparator())
			settingsContent.Add(foldCheck)
			settingsContent.Add(widget.NewSeparator())
			detourBlock()

		default:
			// Вид, которого реестр не знает. Не молчим и не подсовываем чужую
			// форму: показываем тег — единственное, что есть у всякой строки.
			settingsContent.Add(widget.NewLabel(locale.T("Node tag")))
			settingsContent.Add(nodeTagEntry)
		}

		// Раздел «Уведомления» — ПОСЛЕДНИМ блоком формы, под всеми
		// настройками, за разделителем (дизайн владельца 18.09.2026). Та же
		// функция, что в окне Info вкладки Servers (`nodewarn.Section`), а не
		// копия вёрстки: иначе один и тот же код читался бы здесь и там
		// разными словами — ровно то, ради чего пакет `nodewarn` и заведён.
		//
		// Прежде раздел стоял ПЕРВЫМ и отодвигал вниз поля, ради которых окно
		// открывают чаще. Теперь коды свёрнуты в аккордеон и занимают
		// несколько строк — место внизу им по размеру.
		//
		// Источник данных — рабочий буфер окна (`scratch.Node.Warnings`): у
		// окна на УЗЕЛ это коды самого узла, у окна на строку корня —
		// узлового источника (server/chain/auto). У контейнера (папка,
		// подписка) своих кодов нет, Section вернёт nil, и блока не будет —
		// состав со своими кодами живёт на вкладке Preview.
		if warn := nodewarn.Section(scratch.Node.Warnings); warn != nil {
			settingsContent.Add(widget.NewSeparator())
			settingsContent.Add(warn)
		}
		settingsContent.Refresh()
	}
	rebuildSettingsAfterDetour = rebuildSettingsLayout
	rebuildSettingsLayout()
	// Gutter — ВНУТРИ скролла (канонический приём, components.ScrollGutter
	// call pattern): сам скролл встаёт вплотную к краю окна, а содержимое
	// держится от полосы на её ширину. Снаружи (как было) отступ давал пустой
	// столбец рядом с полосой; без отступа вовсе полоса ложилась на текст.
	settingsScroll := container.NewVScroll(
		container.NewBorder(nil, nil, nil, components.NewScrollGutter(), settingsContent))
	settingsScroll.SetMinSize(fyne.NewSize(0, sourceEditSettingsScrollMinH))
	settingsWithGutter := settingsScroll

	previewStatus := widget.NewLabel(locale.T("Loading..."))
	previewStatus.Wrapping = fyne.TextWrapOff
	previewStatusScroll := container.NewHScroll(previewStatus)
	previewListHost := container.NewStack()

	// SPEC 116 W5: контекст операций над узлом контейнера (move/copy/rename/
	// delete). Собирается ДО refreshPreviewTab, потому что список узлов
	// раздаёт его строкам; refreshPreview внутри заполняется ниже, когда
	// функция перерисовки уже существует.
	//
	// reloadScratch — почему он вообще нужен: Move/Copy затрагивают ДВА
	// источника, а рабочая копия окна знает только свой, поэтому эти операции
	// применяются к модели немедленно (см. шапку preview_node_ops.go). После
	// такой мутации снимок окна устарел, и Save записал бы его поверх
	// операции — значит копию обязательно перечитать из живой записи.
	nodeOps := &previewNodeOps{
		presenter:   presenter,
		guiState:    guiState,
		win:         win,
		sourceIndex: sourceIndex,
		kind:        m.Sources[sourceIndex].Kind,
		reloadScratch: func() {
			mm := presenter.Model()
			if mm == nil || sourceIndex < 0 || sourceIndex >= len(mm.Sources) {
				return
			}
			scratch = cloneSource(&mm.Sources[sourceIndex])
		},
	}

	// SPEC 116 W6: «Add nodes…» — наполнение папки. В шапке списка узлов, а не
	// в Settings: это операция над СОСТАВОМ, и её место рядом с составом.
	// У не-папки конструктор возвращает nil, и шапка остаётся прежней строкой
	// состояния — состав подписки принадлежит провайдеру, добавлять в неё
	// руками нечего.
	previewHeader := folderAddNodesHeader(previewStatusScroll, newFolderAddNodes(nodeOps, win))
	// Обкатка заход 3: над списком — «визитка» источника (имя провайдера, его
	// объявление с переносами строк, кнопка поддержки). Preview открывают,
	// чтобы посмотреть состав, и всё, чем подписка себя называет, обязано быть
	// здесь, а не на вкладке Overview, куда не заходят.
	previewTop := container.NewVBox()
	if card := sourcePreviewCard(&m.Sources[sourceIndex]); card != nil {
		previewTop.Add(card)
	}
	previewTop.Add(previewHeader)
	// Внешнего ScrollGutter нет (обкатка заход 3): полосу прокрутки рисует сам
	// widget.List поверх своих строк, а отступ справа складывался с ней и
	// отодвигал весь список от края на двойную ширину.
	previewBox := container.NewBorder(previewTop, nil, nil, nil, previewListHost)

	previewRefreshSeq := 0
	// fetchInProgress: предохранитель от двойного клика "Fetch now" пока
	// goroutine ещё качает. Гард читается только на UI-thread (set перед
	// go-фоновой fetch'ей, clear на UI-thread в callback).
	fetchInProgress := false
	var refreshPreviewTab func()
	// triggerOneShotFetch — клик по "Fetch now" в Preview tab когда нет .raw кэша.
	// Тот же поток что refreshOneSourceFromUI в Sources tab: snapshot источника,
	// RefreshSourceInPlace в горутине, на UI-thread мигрируем обновлённый snapshot
	// (включая обновлённую Meta) обратно в model + вызываем refreshPreviewTab
	// чтобы новый .raw был прочитан и preview отрендерился.
	triggerOneShotFetch := func() {
		if fetchInProgress {
			return
		}
		fetchInProgress = true
		previewStatus.SetText(locale.T("Loading..."))
		previewListHost.Objects = nil
		previewListHost.Add(layout.NewSpacer())
		previewListHost.Refresh()
		m := presenter.Model()
		if m == nil || sourceIndex >= len(m.Sources) {
			fetchInProgress = false
			return
		}
		// Snapshot источника на UI-thread. Глубокая копия обязательна: горутина
		// читает Skip и гоняет merge по Nodes/PendingDisabled, а поверхностная
		// копия разделила бы backing-массивы с моделью и scratch'ем UI-потока.
		// Реализация общая с кнопкой ↻ строки — deepCopySourceForFetch.
		snapshot := m.Sources[sourceIndex]
		deepCopySourceForFetch(&snapshot)
		// SPEC 118 W6 (хвост ревью W3): ревизия модели на момент снятия
		// снимка. Окно источника правит МОДЕЛЬ на Save, а Save доступен всё
		// время полёта fetch'а — запись снимка целиком откатила бы его.
		revAtStart := m.Revision
		configService := presenter.ConfigServiceAdapter()
		go func() {
			_, fetchErr := configService.RefreshSourceInPlace(&snapshot)
			fyne.Do(func() {
				fetchInProgress = false
				defer func() {
					if importRules != nil {
						importRules.Fetched(fetchErr)
					}
				}()
				if fetchErr != nil {
					previewStatus.SetText(locale.Tf("Local outbounds: %d · Servers: load failed — %s", 0, fetchErr.Error()))
					previewListHost.Objects = nil
					previewListHost.Refresh()
					return
				}
				// Snapshot обратно в model: поиск по ID (slice мог
				// реаллокнуться), а при изменившейся ревизии — только поля
				// результата fetch'а поверх живой записи.
				m := presenter.Model()
				if !wizardbusiness.ApplyFetchSnapshot(m, &snapshot, revAtStart) {
					return
				}
				// Состав узлов сменился — без инвалидции кэш превью (и
				// счётчики, и кандидаты позиций цепочек) оставались бы от
				// старого тела до случайной другой мутации.
				wizardbusiness.InvalidateNodePool(m)
				wizardbusiness.InvalidateSourceNodeCounts(m)
				presenter.MarkAsChanged()
				// SPEC 118 W3: fetch-merge наполнил канонические nodes[] —
				// мутация модели, ревизия обязана вырасти.
				m.BumpRevision()
				if refreshPreviewTab != nil {
					refreshPreviewTab()
				}
			})
		}()
	}
	refreshPreviewTab = func() {
		previewRefreshSeq++
		seq := previewRefreshSeq
		previewStatus.SetText(locale.T("Loading..."))
		previewListHost.Objects = nil
		previewListHost.Add(layout.NewSpacer())
		previewListHost.Refresh()
		go func() {
			model := presenter.Model()
			// rows — состав контейнера строками: собравшиеся узлы и
			// неразобранные записи в порядке nodes[] (SPEC 116 W11,
			// preview_rows.go).
			var rows []previewRow
			var err error
			// Блоков НАД списком здесь больше нет вовсе. «Why nodes were
			// rejected» упразднён в W11 (роль построчных причин взяли
			// ⚠-строки самих записей), склеенная строка «provider says: …» —
			// в W13: анонсы провайдера это записи тела, и каждая стоит своей
			// строкой состава на своём месте. Диагностика fetch'а целиком
			// живёт в Overview — рядом со статусом источника, а не поверх его
			// состава.
			// needsFetch — true когда нет .raw кэша для subscription: UI должен
			// показать кнопку "Fetch now" вместо просто текста ошибки.
			needsFetch := false

			// SPEC 118 Т8: превью читает МАТЕРИАЛИЗОВАННЫЕ узлы — те же,
			// из которых собирается конфиг. Разбора тут больше нет: тела
			// разобраны один раз (fetch либо миграция) и лежат в состоянии.
			//
			// Подписка без единого узла = «её ещё ни разу не обновляли»
			// (или последний ответ был недостоверен): показываем affordance
			// одноразового fetch'а, а не пустой список.
			if model != nil && sourceIndex < len(model.Sources) {
				src := model.Sources[sourceIndex]
				switch src.Kind {
				case wizardmodels.SourceKindFolder, wizardmodels.SourceKindSubscription:
					if len(src.Nodes) == 0 {
						needsFetch = src.Kind == wizardmodels.SourceKindSubscription
					} else {
						emitted := config.EmitCanonicalSource(src.ToProxySourceV4(), sourceIndex, map[string]int{})
						rows = buildPreviewRows(src.Nodes, emitted.Nodes)
						annotatePreviewGroupRows(rows, src.Nodes, model.Sources, src.ID)
					}
				default:
					emitted := config.EmitCanonicalSource(src.ToProxySourceV4(), sourceIndex, map[string]int{})
					rows = buildPreviewRows(nil, emitted.Nodes)
					if len(rows) == 0 && len(emitted.Warnings) == 0 {
						err = fmt.Errorf("%s", locale.T("node has no body — set a URI or JSON"))
					}
				}
			}
			fyne.Do(func() {
				if seq != previewRefreshSeq {
					return
				}
				previewListHost.Objects = nil
				if needsFetch {
					previewStatus.SetText(locale.T("Subscription has not been fetched yet"))
					hint := widget.NewLabel(locale.T(sourcePreviewNoCacheHintText))
					hint.Wrapping = fyne.TextWrapWord
					hint.Importance = widget.LowImportance
					fetchBtn := widget.NewButtonWithIcon(
						locale.T("Fetch now"),
						nil,
						triggerOneShotFetch,
					)
					fetchBtn.Importance = widget.HighImportance
					// Сборка: hint вверху, кнопка под ним, остальное место — spacer.
					previewListHost.Add(container.NewVBox(
						hint,
						container.NewHBox(fetchBtn, layout.NewSpacer()),
						layout.NewSpacer(),
					))
					previewListHost.Refresh()
					return
				}
				unsupportedCount := previewRowsUnsupported(rows)
				if err != nil {
					previewStatus.SetText(locale.Tf("Local outbounds: %d · Servers: load failed — %s", 0, err.Error()))
				} else if unsupportedCount > 0 {
					// Отбракованные записи названы отдельным слагаемым: они
					// часть состава, но не серверы, и сложить их в одно число
					// значило бы соврать про то, что уедет в конфиг.
					previewStatus.SetText(locale.Tf("%d server(s) from %d source(s)",
						previewRowsSupported(rows), 1) +
						locale.Tf(" + %d unsupported", unsupportedCount))
				} else {
					previewStatus.SetText(locale.Tf("%d server(s) from %d source(s)", previewRowsSupported(rows), 1))
				}
				// Склеенной строки «provider says: …» над списком больше нет
				// (SPEC 116 W13): анонсы провайдера — записи тела, и каждая
				// живёт СВОЕЙ строкой состава узлом kind=unsupported на своём
				// месте. Диагностический канал `Meta.ProviderAnnounce`
				// (заголовок HTTP / `#announce:`) остался, но его дом —
				// Overview, где живёт вся диагностика fetch'а.
				if err == nil {
					if len(rows) == 0 {
						lbl := widget.NewLabel(locale.T("No servers found."))
						lbl.Importance = widget.LowImportance
						// Spacer below pushes label to top instead of centering blank space.
						previewListHost.Add(container.NewVBox(lbl, layout.NewSpacer()))
					} else {
						nn := rows
						// SPEC 094 D4: у каждой ноды переключатель «включена».
						// Отметка живёт по идентичности узла — сырому тегу
						// источника (SPEC 112), поэтому переживает смену
						// сервера под тем же именем и правку tag_prefix.
						identities := make([]string, len(nn))
						for i := range nn {
							identities[i] = nn[i].RawTag
						}
						// SPEC 116 W5 (П5): порядок узлов таскается ВНУТРИ
						// контейнера — и только у папки. Порядок узлов подписки
						// задаёт тело провайдера (merge кладёт свежие в порядке
						// тела), и перестановка потерялась бы на первом же
						// обновлении. Границу контейнера drag не пересекает по
						// построению: группа перетаскивания живёт внутри одного
						// списка и знает только его слоты.
						var dragGroup *fynewidget.DragReorderGroup
						if nodeOps.reorderAllowed() {
							dragGroup = fynewidget.NewDragReorderGroup(func(from, to int) {
								nodeOps.applyReorder(identities, from, to)
							})
							dragGroup.Total = len(nn)
						}
						// widget.List сам виртуализирует scroll — не оборачиваем в
						// NewScroll/NewVScroll (двойной scroll + ограничивающий
						// MinSize 280px не давал списку расти на всю высоту).
						// Truncation=Ellipsis для длинных тегов → "...".
						srvList := widget.NewList(
							func() int { return len(nn) },
							func() fyne.CanvasObject {
								check := widget.NewCheck("", nil)

								// Имя и подзаголовок — как в списке серверов:
								// у провайдера часто по два сервера на страну
								// под одним именем, и различает их только
								// «протокол·транспорт·security».
								name := canvas.NewText("", theme.Color(theme.ColorNameForeground))
								name.TextSize = previewNameTextSize
								// БЕЗ Italic: у эмодзи нет курсивного глифа, Fyne
								// берёт его из emoji-шрифта с другой базовой
								// линией — значки режима групп повисали выше
								// наклонного текста.
								sub := canvas.NewText("", theme.Color(theme.ColorNamePlaceHolder))
								sub.TextSize = previewSubtitleTextSize
								// Иконка «к сведению» — в подстроке, обе её
								// позиции создаются ОДИН раз и дальше только
								// показываются/прячутся: строки widget.List
								// переиспользуются, и пересборка контейнера
								// порвала бы разбор дерева в updateItem ниже.
								subLine := nodewarn.NewInfoSubtitleLine(sub)

								titleBox := container.New(
									previewTightVBox{gap: previewTitleSubtitleGap},
									name, subLine.Content)
								// Ведущий кластер — ВСЕГДА HBox, даже когда
								// захвата нет: иначе разбор строки в updateItem
								// зависел бы от вида контейнера, а это ровно та
								// развилка «не server ⇒ подписка», от которой уже
								// пришлось лечить окно (Д3). Без захвата на его
								// месте стоит распорка той же ширины — колонка
								// чекбоксов не съезжает между видами.
								var grip fyne.CanvasObject
								if dragGroup != nil {
									grip = fynewidget.NewDragHandle(dragGroup, 0, nil)
								} else {
									grip = fynewidget.NewDragHandleSpacer()
								}
								lead := container.NewHBox(grip, check)
								row := container.NewBorder(nil, nil, lead, nil, titleBox)

								// Правый клик по строке — контекстное меню с
								// «Info»: разобранные поля и JSON, который
								// уйдёт в конфиг. Обработчик ставится в
								// updateItem, где известен узел.
								//
								// Под строкой — тень подсветки свежей копии
								// «Duplicate» (copy_highlight.go): строки
								// переиспользуются, поэтому она есть всегда и
								// включается в updateItem.
								return fynewidget.NewSecondaryTapWrap(
									container.NewStack(newCopyHighlightRect(), row))
							},
							func(id int, o fyne.CanvasObject) {
								wrap, ok := o.(*fynewidget.SecondaryTapWrap)
								if !ok {
									return
								}
								pr := nn[id]
								// SPEC 116 W5: меню получает СЫРОЙ тег
								// отдельным параметром — node.Tag финальный
								// (прошёл политику папки и уникализацию), а
								// операции адресуют узел его идентичностью.
								rawTag := identities[id]
								// SPEC 116 W11: полный текст причины — тултипом
								// по наведению. В подстроке он не помещается, а
								// причины длинные по построению («empty user id
								// — the server returned a placeholder…»).
								wrap.SetToolTip(previewRowToolTip(pr))
								// W13 заход 2: клик открывает ТО ЖЕ окно узла, что
								// карандаш строки и первый пункт меню — окна
								// «Node info…» больше не существует.
								wrap.OnPrimary = func(fyne.KeyModifier) {
									showPreviewNodeEditWindow(pr, rawTag, nodeOps)
								}
								wrap.OnSecondary = func(pe *fyne.PointEvent) {
									showPreviewRowContextMenu(win, pr, rawTag, nodeOps, pe)
								}

								stack, ok := wrap.Content.(*fyne.Container)
								if !ok || len(stack.Objects) < 2 {
									return
								}
								hl, _ := stack.Objects[0].(*fyne.Container)
								setCopyHighlight(hl, rowKey{scope: scratch.ID, name: rawTag})
								row, ok := stack.Objects[1].(*fyne.Container)
								if !ok || len(row.Objects) < 2 {
									return
								}
								titleBox, _ := row.Objects[0].(*fyne.Container)
								lead, _ := row.Objects[1].(*fyne.Container)
								if lead == nil || len(lead.Objects) < 2 {
									return
								}
								// Строка списка ПЕРЕИСПОЛЬЗУЕТСЯ: и захват, и
								// регистрация геометрии обязаны перепривязаться к
								// текущему слоту, иначе два индекса заявят одну
								// полосу экрана и бросок уйдёт в чужое место
								// (см. RegisterRecycled).
								if h, isHandle := lead.Objects[0].(*fynewidget.DragHandle); isHandle && dragGroup != nil {
									h.SetIndex(id)
									dragGroup.RegisterRecycled(id, wrap)
								}
								check, _ := lead.Objects[1].(*widget.Check)
								if titleBox == nil || check == nil || len(titleBox.Objects) < 2 {
									return
								}
								name, _ := titleBox.Objects[0].(*canvas.Text)
								// Подстрока — строка с местами под иконку
								// info: [иконка, текст, иконка].
								subLine := nodewarn.BindInfoSubtitleLine(titleBox.Objects[1])
								subBox, _ := titleBox.Objects[1].(*fyne.Container)
								if name == nil || subLine == nil || subBox == nil {
									return
								}
								sub, _ := subBox.Objects[1].(*canvas.Text)
								if sub == nil {
									return
								}

								// Имя ЧИСТОЕ: знак info переехал в подстроку
								// (правка владельца) — имя адресует узел.
								name.Text = previewRowTitle(pr)
								name.Color = theme.Color(theme.ColorNameForeground)
								name.Refresh()

								sub.Text = previewRowSubtitle(pr)
								if previewRowWarn(pr) {
									// Причина — там же, где у остальных строк
									// «протокол·транспорт·security»: подстрока
									// строки отвечает на «что это», и у
									// неразобранной записи ответ ровно такой.
									// SPEC 131 §6: тем же цветом красится
									// подстрока узла с деградацией — знак один
									// на оба смысла, развилки в строке нет.
									sub.Color = theme.Color(theme.ColorNameWarning)
								} else {
									sub.Color = theme.Color(theme.ColorNamePlaceHolder)
								}
								sub.Refresh()
								// Слева у здорового узла, в конце — у узла с
								// ✖/⚠: начало подстроки принадлежит старшему
								// уровню.
								subLine.Update(pr.Warnings)

								identity := identities[id]
								if pr.Unsupported {
									// Неразобранная запись включению не подлежит
									// (собирать из неё нечего): чекбокс пустой и
									// задизейблен — обещать включение, которого
									// модель не допускает, нельзя.
									check.OnChanged = nil
									check.SetChecked(false)
									check.Disable()
									return
								}
								// Узел без идентичности выключать нельзя:
								// отметку не к чему привязать, и она поехала бы
								// на соседа при следующем обновлении.
								if identity == "" {
									check.OnChanged = nil
									check.SetChecked(true)
									check.Disable()
									return
								}
								check.Enable()
								check.OnChanged = nil
								check.SetChecked(nodeEnabledInSource(&scratch, identity))
								check.OnChanged = func(enabled bool) {
									setNodeEnabled(&scratch, identity, enabled)
									// Журнал правок окна: на Save тумблер
									// применится поверх живой записи модели
									// (блокер 2 ревью W3).
									enabledEdits[identity] = enabled
								}
							},
						)
						// SPEC 131 §6: сводка деградаций конвейера — ПОД
						// списком, одной строкой с раскрытием. Над списком её
						// быть не может: список виртуализирован и растёт на
						// всю высоту, а сводка отвечает на вопрос, который
						// возникает уже после взгляда на состав.
						if block := previewWarningsBlock(nn); block != nil {
							previewListHost.Add(container.NewBorder(nil, block, nil, nil, srvList))
						} else {
							previewListHost.Add(srvList)
						}
						// Новая строка (copy_highlight.go) — показать её
						// прокруткой, один раз на подсветку.
						scrollListToCopyHighlight(srvList, len(nn), func(i int) rowKey {
							return rowKey{scope: scratch.ID, name: identities[i]}
						})
					}
				}
				previewListHost.Refresh()
			})
		}()
	}
	// Замыкание существует только теперь — операции над узлом обязаны
	// перерисовать список после немедленной мутации модели.
	nodeOps.refreshPreview = refreshPreviewTab

	// JSON tab — как источник распакуется в sing-box (та же точка эмиссии,
	// что у реальной сборки: config.EmitNodeJSONs). Снапшот записи хранилища,
	// который жил здесь раньше, переехал в Overview (блок Storage record).
	//
	//   - server: редактируемый outbound. Apply сохраняет ручной config_json
	//     (переопределяет URI — для протоколов без парсера/конвертера JSON
	//     собирается руками); Reset возвращает генерацию из URI.
	//   - subscription: read-only распаковка кэшированного body — правки
	//     перезатёр бы первый же сетевой refresh.
	isServerSource := view.isServer

	// Сервер и цепочка — редактор (fynewidget.JSONEditor), у них есть
	// Apply; подписка и папка — read-only просмотр (fynewidget.JSONView) с
	// выделением и копированием. Оба — pretty-view в свежих сборках, Entry
	// на Win7.
	lastSetJSON := ""
	var jsonEditor fynewidget.JSONEditor
	var jsonViewer fynewidget.JSONView
	var jsonArea fyne.CanvasObject
	if isServerSource || isChainSource {
		jsonEditor = fynewidget.NewJSONEditor("")
		jsonArea = jsonEditor.Object()
	} else {
		jsonViewer = fynewidget.NewJSONView("")
		jsonArea = jsonViewer.Object()
	}
	setJSONText := func(s string) {
		lastSetJSON = s
		if jsonEditor != nil {
			jsonEditor.SetText(s)
		} else {
			jsonViewer.SetText(s)
		}
	}
	// Gutter внутри скролла — тот же приём, что у Settings.
	jsonScroll := container.NewVScroll(container.NewBorder(nil, nil, nil,
		components.NewScrollGutter(),
		container.NewStack(
			canvas.NewRectangle(color.Transparent),
			jsonArea,
		)))
	jsonScroll.SetMinSize(fyne.NewSize(0, sourceEditJSONScrollMinH))

	jsonStatus := widget.NewLabel("")
	jsonStatus.Wrapping = fyne.TextWrapWord

	// Поля, которые допишет сборка: только просмотр, в тело не попадают.
	jsonAddsView := fynewidget.NewJSONView("")
	jsonAddsScroll := container.NewScroll(jsonAddsView.Object())
	jsonAddsScroll.SetMinSize(fyne.NewSize(0, sourceEditJSONAddsMinH))
	jsonAddsBox := container.NewVBox(widget.NewLabel(locale.T("Added by the build (read-only)")), jsonAddsScroll)
	jsonAddsBox.Hide()

	// doRefreshJSONTab — безусловный рендер (Apply/Reset). refreshJSONTab —
	// обёртка для tabs.OnSelected/afterSync: она не затирает незаApplied
	// ручные правки в server-режиме (текст отличается от последнего
	// установленного → пользователь редактирует).
	var doRefreshJSONTab func()

	// applyJSONEdit — Apply вкладки JSON. onApplied (может быть nil) зовётся
	// только при успехе: так «Apply and save» вопроса о неприменённой правке
	// продолжает Save лишь после того, как правка легла в копию. owner —
	// окно для сообщений после успеха: при Save окно узла тут же закрывается,
	// и сообщение на нём умерло бы, не показавшись.
	applyJSONEdit := func(owner fyne.Window, onApplied func()) {
		done := func() {
			if onApplied != nil {
				onApplied()
			}
		}
		text := strings.TrimSpace(jsonEditor.Text())
		if text == "" {
			dialog.ShowError(errors.New(locale.T("JSON is empty.")), win)
			return
		}
		// Общая проверка на объект с непустым `type` — до ветвления: ядро
		// не принимает outbound без типа НИ у сервера, ни у цепочки, и
		// сказать это одной внятной строкой лучше, чем двумя разными из
		// глубины каждой ветки.
		//
		// SPEC 121 §5.1: исключение — ДОКУМЕНТ узла. У него
		// `type` на верхнем уровне и не может быть: тип живёт у записи внутри
		// `outbounds`/`endpoints`, и проверяет его разбор документа. У цепочки
		// документов не бывает — там своя ветка ниже.
		//
		// Контракт 1.1.88: массив тел — тоже форма ввода; в источник уходит
		// первый элемент, его `type` проверяет разбор массива.
		//
		// Комментарии `//`, `#`, `/* */` (контракт 1.1.172) разбору не нужны:
		// проверки идут по тексту без них, а в applyServerBodyJSON уходит
		// текст как набран — исходник узла хранит его с комментариями.
		isDoc, isArray, err := classifyJSONEditInput(text, isChainSource)
		if err != nil {
			dialog.ShowError(err, win)
			return
		}
		parseText := jsonfmt.StripComments(text)
		// SPEC 110: у цепочки правится СВОЙ объект, а не ConfigJSON —
		// последнего у неё нет, и правка ушла бы в никуда. Обратно
		// разбираем только то, чем цепочка является: позиции и настройки
		// звеньев; чужие ключи молча не принимаем — иначе пользователь
		// решил бы, что вписал рабочую настройку.
		if isChainSource {
			var parsed struct {
				Outbounds                 []string               `json:"outbounds"`
				InterruptExistConnections bool                   `json:"interrupt_exist_connections"`
				Rewrite                   map[string]interface{} `json:"rewrite"`
			}
			if err := json.Unmarshal([]byte(parseText), &parsed); err != nil {
				dialog.ShowError(errors.New(locale.Tf("Invalid JSON: %s", err.Error())), win)
				return
			}
			// SPEC 189: ключи звеньев сняты из ядра (SPEC 165) — их запись
			// здесь не настройка, а отказ загрузки всего конфига.
			var keys map[string]json.RawMessage
			_ = json.Unmarshal([]byte(parseText), &keys)
			for _, key := range []string{"idle_timeout", "strip_evasion", "strip"} {
				if _, has := keys[key]; has {
					dialog.ShowError(errors.New(locale.Tf("The chain key %s is removed from the core: a chain no longer creates link copies, and strip filters moved to lx.detour.strip. Remove the key.", key)), win)
					return
				}
			}
			c := &configtypes.SourceChain{
				Hops:                      parsed.Outbounds,
				InterruptExistConnections: parsed.InterruptExistConnections,
				Rewrite:                   parsed.Rewrite,
			}
			// Отвергаем правку, на которой ядро не стартует: показать
			// ошибку здесь дешевле, чем дать сохранить и обнаружить, что
			// VPN не поднимается.
			if reason := config.ChainEmitError(scratch.NodeTagOrLabel(), c); reason != "" {
				dialog.ShowError(errors.New(reason), win)
				return
			}
			// Позиции из JSON приезжают финальными ТЕГАМИ — форма ядра другой
			// адресации не знает. Разворачиваем их в ссылки по кандидатам:
			// тег узла папки иначе лёг бы корневой ссылкой в никуда.
			jsonHops := chainLinksFromTags(chainTabBody, parsed.Outbounds)
			applyChainFormToSource(&scratch, c, jsonHops)
			if chainTabBody != nil {
				// Форма и JSON — два вида одного объекта: список позиций
				// обязан показать то, что сейчас вписали.
				chainTabBody.Load(c, jsonHops)
			}
			doRefreshJSONTab()
			done()
			// SPEC 117: правка буферизуется в копии — модель тронет Save.
			return
		}
		// SPEC 118 Т8: вкладка JSON server-узла — ПРЯМОЙ редактор тела.
		// Разбор, проверка и материализация — в applyServerBodyJSON: одна
		// точка на весь путь «текст → тело», и ошибка в ней означает ОТКАТ
		// (узел остаётся прежним), а не полупринятую правку.
		//
		// SPEC 116 W5 (Д5, критерий A4): правка тела — «ручной чих» по копии
		// узла подписки, и она разыменовывает узел. Признак снимается ДО
		// материализации: та пересаживает Origin целиком, и после неё узнать,
		// была ли связь, уже негде.
		apply := func() {
			hadSubURL := scratch.Origin != nil && scratch.Origin.SubURL != ""
			if err := applyServerBodyJSON(&scratch.Node, text, ownContainer); err != nil {
				// Документ отвергается СВОЕЙ причиной («лишний ключ», «два узла»):
				// обёртка «Invalid JSON» врала бы — JSON как раз валиден.
				if isDoc {
					dialog.ShowError(errors.New(locale.Tf("Node document rejected: %s", err.Error())), win)
				} else {
					dialog.ShowError(errors.New(locale.Tf("Invalid JSON: %s", err.Error())), win)
				}
				return
			}
			// Разыменование делает ОБЩАЯ точка (business.DereferenceNodeOrigin), а
			// не «Origin без subUrl» побочкой материализации: правило Д5 обязано
			// быть выполнено явно, иначе первая же правка материализатора,
			// научившаяся переносить поля Origin, тихо его отменит.
			if dereferenceEditedSourceNode(&scratch) || hadSubURL {
				notifyNodeDereferenced(owner, scratch.NodeTagOrLabel())
			}
			// Документ и массив — формы ввода (контракт 1.1.88): сохранено
			// только тело узла, об остатке — одно сообщение на сохранение.
			if (isDoc || isArray) && jsonInputDropsRest(text) {
				dialog.ShowInformation(locale.T("Node saved"),
					wizardbusiness.NodeInputDroppedMessage(), owner)
			}
			// Раскладка пересобирается всегда: источник мог смениться со
			// ссылки/INI на JSON (другая подпись поля), а блоки, читающие
			// тело (обфускация, роль Tailscale), обязаны показать то, что в
			// узле после правки.
			rebuildSettingsLayout()
			doRefreshJSONTab()
			done()
		}
		// Свой узел из ссылки или INI после правки JSON теряет исходник и
		// становится авторским (контракт 1.1.88, LxBox §576): спросить до.
		if ownEditDropsOrigin(&scratch.Node, ownContainer) {
			dialog.ShowConfirm(
				locale.T("Replace the source with JSON?"),
				locale.T("This node was added from a share link or a WireGuard config. Saving the JSON replaces that source with the JSON: the link or config is no longer kept, and the app stops fixing the node's settings. It will only report problems. Continue?"),
				func(ok bool) {
					if ok {
						apply()
					}
				}, win)
			return
		}
		apply()
	}
	jsonApplyBtn := widget.NewButton(locale.T("Apply JSON"), func() {
		applyJSONEdit(win, nil)
	})
	// «Regen from raw» (SPEC 118 Т8): тело пересоздаётся из origin.raw.
	// Неразбираемый raw = ошибка и ОТКАТ — узел не портится.
	jsonResetBtn := widget.NewButton(locale.T("Regen from raw"), func() {
		raw := sourceOriginURI(&scratch)
		if raw == "" {
			return
		}
		dialog.ShowConfirm(
			locale.T("Regen from raw"),
			locale.T("Rebuild the outbound from the original URI/JSON, discarding manual edits?"),
			func(ok bool) {
				if !ok {
					return
				}
				// SPEC 116 W5 (Д5, критерий A4): Regen — второй повод
				// разыменования из тех же правил, что и правка тела.
				hadSubURL := scratch.Origin != nil && scratch.Origin.SubURL != ""
				if err := regenServerBodyFromRaw(&scratch.Node); err != nil {
					// Откат: тело остаётся прежним, узел не испорчен, и
					// разыменовывать нечего — правки не случилось.
					dialog.ShowError(errors.New(locale.Tf("URI does not unpack: %s. You can write the outbound JSON by hand and press Apply.", err.Error())), win)
					return
				}
				if dereferenceEditedSourceNode(&scratch) || hadSubURL {
					notifyNodeDereferenced(win, scratch.NodeTagOrLabel())
				}
				rebuildSettingsLayout()
				doRefreshJSONTab()
			}, win)
	})
	jsonResetBtn.Disable()

	// refreshServerJSONTab — синхронный рендер для server-source (без сети).
	// refreshChainJSONTab — вкладка JSON у цепочки (SPEC 110).
	//
	// Показывает ОБЪЕКТ, который уедет в конфиг, а не тело подписки: у
	// цепочки нет ни URL, ни кэшированного body, и общая ветка подписок
	// показывала ей «Subscription has not been fetched yet» — текст про
	// сущность, которой здесь нет.
	//
	// Вкладка редактируемая, потому что `rewrite` правится только тут:
	// это произвольный merge-patch по типам протоколов, и урезанная форма
	// молча теряла бы ключи, которых не знает.
	refreshChainJSONTab := func() {
		// Позиции берём с формы: только она умеет развернуть ссылки в
		// финальные теги, которых ждёт эмиттер цепочек.
		var c *configtypes.SourceChain
		if chainTabBody != nil {
			c = chainTabBody.Collect()
		}
		if c == nil {
			c = chainFormSettings(&scratch)
		}
		if c == nil {
			c = &configtypes.SourceChain{}
		}
		tag := scratch.NodeTagOrLabel()
		if tag == "" {
			tag = locale.T("unnamed")
		}
		ob := config.ChainOutboundObject(tag, c)
		raw, err := json.MarshalIndent(ob, "", "  ")
		if err != nil {
			jsonStatus.SetText(locale.Tf("URI does not unpack: %s. You can write the outbound JSON by hand and press Apply.", err.Error()))
			return
		}
		setJSONText(string(raw))
		// Причина, по которой объект не поедет в конфиг, важнее самого
		// объекта: без неё пользователь смотрит на валидный JSON и не
		// понимает, почему маршрут не работает.
		if reason := config.ChainEmitError(tag, c); reason != "" {
			jsonStatus.SetText("⚠️ " + reason)
		} else {
			jsonStatus.SetText(locale.T("Chain is ready to build"))
		}
		jsonResetBtn.Enable()
	}

	setJSONAdds := func(adds string) {
		jsonAddsView.SetText(adds)
		if adds == "" {
			jsonAddsBox.Hide()
			jsonScroll.SetMinSize(fyne.NewSize(0, sourceEditJSONScrollMinH))
			return
		}
		jsonAddsBox.Show()
		jsonScroll.SetMinSize(fyne.NewSize(0, sourceEditJSONWithAddsMinH))
	}

	refreshServerJSONTab := func() {
		// Тело, которое окно сейчас показывает, — точка отсчёта для записи
		// формой (afterFormWrite): Apply и Regen свой исходник уже записали.
		bodySettled = append(json.RawMessage(nil), scratch.Body...)
		// SPEC 118 Т8: вкладка показывает ТЕЛО узла — ровно то, что уедет в
		// config.json (плюс tag/detour, которые штампует сборка). Разбора
		// здесь нет: тело материализовано и лежит в состоянии.
		if len(scratch.Body) > 0 {
			text := string(scratch.Body)
			var buf bytes.Buffer
			if err := json.Indent(&buf, scratch.Body, "", "  "); err == nil {
				text = buf.String()
			}
			status := locale.T("The outbound as it will reach the config.")
			adds := tailscaleBuildAdditionsJSON(scratch.Body, scratch.NodeTagOrLabel(), scratch.StateDirID, wizardbusiness.TailscaleRemoteRootOf(presenter.Model()))
			if adds != "" {
				status = locale.T("The node as stored. The build adds the fields below to the config.")
			}
			// Исходник с комментариями показывается как набран: иначе
			// закомментированная строка пропадала с экрана после Apply.
			if authored, ok := authoredJSONWithComments(&scratch.Node); ok {
				text = authored
				status = locale.T("The node as you wrote it. Commented-out lines do not reach the config.")
				if adds != "" {
					status = locale.T("The node as you wrote it. Commented-out lines do not reach the config; the build adds the fields below.")
				}
			}
			setJSONAdds(adds)
			setJSONText(text)
			jsonStatus.SetText(status)
			if sourceOriginURI(&scratch) != "" {
				jsonResetBtn.Enable()
			} else {
				jsonResetBtn.Disable()
			}
			return
		}
		jsonResetBtn.Disable()
		setJSONAdds("")
		setJSONText("")
		if raw := sourceOriginURI(&scratch); raw == "" {
			jsonStatus.SetText(locale.T("No URI set. Paste a sing-box outbound object below and press Apply."))
		} else {
			jsonStatus.SetText(locale.Tf("URI does not unpack: %s. You can write the outbound JSON by hand and press Apply.", raw))
			jsonResetBtn.Enable()
		}
	}

	// Regen из блока Origin умеет обновить вкладку JSON только после того,
	// как та собрана: до этого момента ссылка nil и Regen из формы недоступен.
	refreshJSONAfterOriginRegen = func() {
		if doRefreshJSONTab != nil {
			doRefreshJSONTab()
		}
	}

	doRefreshJSONTab = func() {
		if isChainSource {
			refreshChainJSONTab()
			return
		}
		if isServerSource {
			refreshServerJSONTab()
			return
		}
		// Контейнер (подписка либо папка): тела уже материализованы —
		// рендерим их синхронно и read-only (SPEC 118 Т8: узлы подписки
		// несвободны; правка узлов папки — вкладка Preview, SPEC 116 W5).
		model := presenter.Model()
		if model == nil || sourceIndex >= len(model.Sources) {
			setJSONText("")
			jsonStatus.SetText("")
			return
		}
		src := model.Sources[sourceIndex]
		if len(src.Nodes) == 0 {
			setJSONText("")
			// SPEC 116 W4: пустая папка — законное состояние, а не «ещё не
			// обновляли»: сети за ней нет и обновлять её нечем.
			if isFolderSource {
				jsonStatus.SetText(locale.T("This folder has no nodes yet."))
			} else {
				jsonStatus.SetText(locale.T("Subscription has not been fetched yet"))
			}
			return
		}
		emitted := config.EmitCanonicalSource(src.ToProxySourceV4(), sourceIndex, map[string]int{})
		text, status := renderUnpackedNodes(emitted.Nodes, wizardbusiness.TailscaleRemoteRootOf(model))
		setJSONText(text)
		jsonStatus.SetText(status)
	}

	refreshJSONTab := func() {
		if jsonEditor != nil && jsonEditor.Text() != lastSetJSON {
			return // незаApplied ручные правки — не затирать автообновлением
		}
		doRefreshJSONTab()
	}

	jsonHintKey := "Read-only: the sing-box outbounds this subscription is built from. Nodes of a subscription are not free-form — they are refreshed from the provider." // l10n-key
	switch {
	case isChainSource:
		jsonHintKey = "The chain object exactly as it will reach the config. This is also where rewrite is edited — per-protocol overrides of node options; everything else is easier to change on the Chain tab." // l10n-key
	case isServerSource:
		jsonHintKey = "The sing-box outbound this node is built from. Edit and press Apply to store it; Regen from raw rebuilds it from the original URI/JSON. Tag and detour are restamped by the launcher at build time." // l10n-key
	case view.isAuto:
		jsonHintKey = "Read-only: the group as it is built from its settings. Members are resolved when the config is built — see the build report for the final list." // l10n-key
	case isFolderSource:
		// SPEC 116 W4: текст подписки говорил про провайдера и обновление —
		// у папки нет ни того, ни другого. Read-only вкладка остаётся:
		// узлы папки правятся поштучно, а не одним текстом (SPEC 116 W5).
		jsonHintKey = "Read-only: the sing-box outbounds this folder is built from. Edit a node through its own entry on the Preview tab." // l10n-key
	}
	jsonHint := widget.NewLabel(locale.T(jsonHintKey))
	jsonHint.Wrapping = fyne.TextWrapWord
	jsonScrollWithGutter := jsonScroll
	var jsonCol *fyne.Container
	switch {
	case isServerSource || isChainSource:
		jsonButtonsRow := container.NewHBox(jsonApplyBtn, jsonResetBtn, layout.NewSpacer())
		jsonCol = container.NewVBox(jsonHint, jsonStatus, jsonScrollWithGutter, jsonButtonsRow, jsonAddsBox)
		if inSubscription {
			jsonCol.Objects = append([]fyne.CanvasObject{subscriptionEditNote()}, jsonCol.Objects...)
		}
	default:
		// SPEC 116 W8 (С6/A6): «взять всю папку → JSON». Кнопка живёт здесь, а
		// не в «Add nodes…»: там наполнение, тут обратное направление —
		// выгрузка, и уезжает в буфер ровно то, что показано на этой вкладке
		// (но БЕЗ обрезки по previewNodeCap — см. folder_copy_json.go).
		// У подписки кнопки нет: её состав забирается собственным URL.
		copyBtn := folderCopyJSONButton(isFolderSource, presenter, sourceIndex, win)
		if copyBtn != nil {
			jsonCol = container.NewVBox(jsonHint, jsonStatus, jsonScrollWithGutter,
				container.NewHBox(copyBtn, layout.NewSpacer()))
		} else {
			jsonCol = container.NewVBox(jsonHint, jsonStatus, jsonScrollWithGutter)
		}
	}

	// SPEC 052 phase 8: Overview-tab включает raw body section (раньше был
	// отдельный Raw tab — слили чтобы не дублировать read-only inspection).
	overviewContent, refreshOverviewTab := buildOverviewTab(presenter, sourceIndex, nodeLink)

	settingsTab := container.NewTabItem(locale.T("Settings"), settingsWithGutter)
	previewTab := container.NewTabItem(locale.TN(1, "Preview"), previewBox)
	overviewTab := container.NewTabItem(locale.T("Overview"), overviewContent)
	jsonTab := container.NewTabItem(locale.T("JSON"), jsonCol)
	// Вкладка «Группа» — только у КОНТЕЙНЕРОВ (подписка и папка) и только при
	// включённой свёртке (как «Автовыбор» у Направления, SPEC 104): показывать
	// настройки того, чего нет, — значит предлагать настроить выключённое.
	foldTab := container.NewTabItem(locale.T("Group"), container.NewVScroll(foldTabBody.content))
	var tabs *container.AppTabs
	// Главная вкладка — СВОЯ у каждого вида, а не «Settings для всех, кроме
	// цепочки»: у цепочки это её позиции, у контейнера — состав, у узла —
	// его настройки.
	switch {
	case view.isChain && chainTabBody != nil:
		// У цепочки вкладка позиций — главная и первая: остальное окно
		// (подписка, URI, свёртка) к ней не относится.
		chainTab := container.NewTabItem(locale.T("Chain"),
			container.NewVScroll(chainTabBody.built))
		tabs = container.NewAppTabs(chainTab, jsonTab)
	case groupTabBody != nil:
		// SPEC 201: у ручной группы две главные вкладки — Settings (имя и
		// автовыбор) и Members · N (состав). Открывается Settings, у новой
		// пустой группы — Members: настраивать ей нечего, пока нет членов.
		groupSettingsTab := container.NewTabItem(locale.T("Settings"),
			container.NewVScroll(groupTabBody.settingsView))
		groupMembersTab := container.NewTabItem(MembersTabTitle(groupTabBody.MemberCount()),
			container.NewVScroll(groupTabBody.membersView))
		tabs = container.NewAppTabs(groupSettingsTab, groupMembersTab, jsonTab)
		groupTabBody.onMembersCount = func(n int) {
			if title := MembersTabTitle(n); groupMembersTab.Text != title {
				groupMembersTab.Text = title
				tabs.Refresh()
			}
		}
		if groupTabBody.MemberCount() == 0 {
			tabs.Select(groupMembersTab)
		}
	case view.isContainer:
		// Обкатка заход 3: у КОНТЕЙНЕРА Preview — первая вкладка. К подписке и
		// папке приходят смотреть состав; Settings открывают, когда что-то
		// правят, а это заметно реже. Заодно снимается ленивость показа:
		// первая вкладка активна на открытии и рисуется сразу.
		tabs = container.NewAppTabs(previewTab, settingsTab, overviewTab, jsonTab)
		if m.Sources[sourceIndex].Kind == wizardmodels.SourceKindSubscription {
			importRules = newImportRulesTab(win, srcRef,
				func() *wizardmodels.Source {
					if mm := presenter.Model(); mm != nil && sourceIndex < len(mm.Sources) {
						return &mm.Sources[sourceIndex]
					}
					return nil
				},
				func() {
					// Правила уже записаны в модель: для снимка обновления
					// это правка модели, как любая другая.
					if mm := presenter.Model(); mm != nil {
						presenter.MarkAsChanged()
						mm.BumpRevision()
					}
					triggerOneShotFetch()
				})
			rulesTab := container.NewTabItem(locale.T("Import rules"), importRules.content)
			tabs.SetItems([]*container.TabItem{previewTab, settingsTab, rulesTab, overviewTab, jsonTab})
		}
	case view.isUnsupport:
		// Неразобранная запись: тела нет, и вкладка JSON была бы пустым
		// редактором с кнопками в никуда (тот же расклад, что в окне узла
		// контейнера). Причина и исходник — на Settings.
		tabs = container.NewAppTabs(settingsTab, overviewTab)
	default:
		// Узловой источник (server / auto / неизвестный вид): вкладки Preview
		// нет вовсе (обкатка заход 3: «первая вкладка бессмысленная») —
		// состава у него не бывает, он сам себе узел, и Preview повторял бы
		// его имя третий раз подряд: в заголовке окна, в визитке и в
		// единственной строке списка.
		tabs = container.NewAppTabs(settingsTab, overviewTab, jsonTab)
	}
	syncFoldTabVisible = func() {
		p := srcRef()
		// Свёртка есть только у контейнера — называем его прямо, а не
		// вычитанием узловых видов.
		show := view.isContainer && p != nil && p.Replace != nil
		hasTab := false
		for _, ti := range tabs.Items {
			if ti == foldTab {
				hasTab = true
				break
			}
		}
		switch {
		case show && !hasTab:
			// Сразу ПОСЛЕ Settings: расклад — продолжение галки, а не
			// довесок в конец за JSON. Позиция ищется по самому Settings, а
			// не по индексу: с заходом 3 Preview стоит первой, и жёсткая
			// «единица» вставила бы «Группу» между Preview и Settings.
			at := len(tabs.Items)
			for i, ti := range tabs.Items {
				if ti == settingsTab {
					at = i + 1
					break
				}
			}
			items := make([]*container.TabItem, 0, len(tabs.Items)+1)
			items = append(items, tabs.Items[:at]...)
			items = append(items, foldTab)
			items = append(items, tabs.Items[at:]...)
			tabs.Items = items
			tabs.Refresh()
		case !show && hasTab:
			tabs.Remove(foldTab)
		}
	}
	syncFoldTabVisible()
	afterSync = func() {
		if tabs.Selected() == overviewTab {
			refreshOverviewTab()
		}
		if tabs.Selected() == previewTab {
			refreshPreviewTab()
		}
		if tabs.Selected() == jsonTab {
			refreshJSONTab()
		}
	}
	// Неприменённые правки редакторов окна (вкладка JSON, поле Origin в
	// режиме правки). Текст редактора становится частью копии только по
	// Apply/Regen; Save, Cancel и закрытие окна без вопроса молча его
	// выбрасывали (жалоба владельца 10.12: «поменять json и нажать save —
	// данные просто теряются»).
	jsonGuard := func(applyLabel string, owner fyne.Window) pendingEditGuard {
		return pendingEditGuard{
			pending: func() bool {
				return jsonEditor != nil && editPending(jsonEditor.Text(), lastSetJSON)
			},
			ask: func(answer func(pendingEditChoice)) {
				showPendingEditDialog(win, locale.T("JSON has changes that were not applied."), applyLabel, answer)
			},
			apply:   func(onApplied func()) { applyJSONEdit(owner, onApplied) },
			discard: func() { doRefreshJSONTab() },
		}
	}
	originGuard := func(applyLabel string, owner fyne.Window) pendingEditGuard {
		return pendingEditGuard{
			pending: func() bool {
				return originEditing && editPending(uriEntry.Text, originTextAtOpen)
			},
			ask: func(answer func(pendingEditChoice)) {
				showPendingEditDialog(win, locale.T("Origin has changes that were not applied."), applyLabel, answer)
			},
			apply:   func(onApplied func()) { applyOriginEdit(owner, onApplied) },
			discard: func() { discardOriginEdit() },
		}
	}
	// Перед Save и закрытием окна: сообщения после применения — на
	// родительском окне, окно узла закроется следом.
	closeGuards := func() []pendingEditGuard {
		guards := []pendingEditGuard{
			jsonGuard(locale.T("Apply and save"), parent),
			originGuard(locale.T("Apply and save"), parent),
		}
		if importRules != nil {
			guards = append(guards, importRules.Guard(locale.T("Apply and save")))
		}
		return guards
	}

	// Уход с вкладки JSON с неприменённой правкой. Сама смена вкладки текст
	// не стирает, но любая правка формы на Settings (обфускация, Tailscale,
	// поля узла, Regen источника, detour) перерисовывает JSON из тела —
	// поверх набранного. Поэтому вопрос здесь, а не на каждой правке формы.
	leavingJSONTab := false
	tabs.OnUnselected = func(ti *container.TabItem) {
		if ti != jsonTab || leavingJSONTab {
			return
		}
		g := jsonGuard(locale.T("Apply JSON"), win)
		if !g.pending() {
			return
		}
		// Повторный уход с JSON во время этого Select вопроса не ставит.
		selectQuietly := func(ti *container.TabItem) {
			leavingJSONTab = true
			tabs.Select(ti)
			leavingJSONTab = false
		}
		g.ask(func(c pendingEditChoice) {
			switch c {
			case pendingEditApply:
				// Применение может не пройти (ошибка, отказ во втором
				// вопросе) — тогда человек остаётся у своего текста. Поэтому
				// сначала назад на JSON, а на выбранную вкладку — по успеху.
				target := tabs.Selected()
				selectQuietly(jsonTab)
				applyJSONEdit(win, func() { selectQuietly(target) })
			case pendingEditDiscard:
				doRefreshJSONTab()
			default:
				selectQuietly(jsonTab)
			}
		})
	}
	tabs.OnSelected = func(ti *container.TabItem) {
		switch ti {
		case overviewTab:
			refreshOverviewTab()
		case previewTab:
			refreshPreviewTab()
		case jsonTab:
			refreshJSONTab()
		default:
			// Подписку могло обновить расписание, пока окно открыто.
			if importRules != nil {
				importRules.syncBanner()
			}
		}
	}
	// Стартовая вкладка OnSelected НЕ поднимает (Fyne зовёт его только на
	// смену), а с заходом 3 первой стоит Preview — без явного вызова окно
	// открывалось бы на вечном «Loading…».
	if tabs.Selected() == previewTab {
		refreshPreviewTab()
	}

	cancelBtn := widget.NewButton(locale.T("Cancel"), func() {
		runPendingEditGuards(closeGuards(), win.Close, nil)
	})
	// Крестик окна — тот же Cancel. win.Close() из кода перехват не зовёт.
	win.SetCloseIntercept(func() {
		runPendingEditGuards(closeGuards(), win.Close, nil)
	})
	var doSave func()
	saveBtn := widget.NewButton(locale.T("Save"), func() {
		runPendingEditGuards(closeGuards(), doSave, nil)
	})
	doSave = func() {
		// Свёртка собирается ЗДЕСЬ, а не только по событиям отдельных
		// виджетов: у Interval/URL/Tolerance/липкости обработчиков нет, и
		// правка «зайти на Группу, поменять интервал, Save» молча терялась —
		// applyFoldFromForm срабатывал лишь на галку и селект режима.
		if p := srcRef(); p != nil && foldCheck.Checked {
			p.Replace = foldTabBody.Collect(defaultReplaceTag(p, sourceIndex))
		}
		// Тег цепочки финализируется с формы: пустое поле = «тега нет»
		// (откат на подпись через NodeTagOrLabel) — посимвольный обработчик
		// его намеренно не стирал. Пустой состав — всё же цепочка: тип
		// обязан остаться консистентным, а сборка сама объяснит, чего не
		// хватает (прежний контракт applyProxyEditToSource).
		if isChainSource {
			if chainTabBody != nil {
				// SPEC 189: кольцо или конфликт цепочки — сохранить нельзя
				// (решение владельца 26.11); текст подсказывает, что скопировать.
				if problems := chainTabBody.blockingProblems(); len(problems) > 0 {
					dialog.ShowError(errors.New(strings.Join(problems, "\n\n")), win)
					return
				}
				scratch.Tag = strings.TrimSpace(chainTabBody.Tag())
				applyChainFormToSource(&scratch, chainTabBody.Collect(), chainTabBody.CollectLinks())
			}
		}
		// SPEC 201: группа финализируется с формы — у полей автовыбора
		// (интервал, URL, tolerance) своих обработчиков нет.
		if groupTabBody != nil {
			if groupTabBody.Tag() == "" {
				dialog.ShowError(errors.New(locale.T("The group needs a name: Directions and other groups reference it.")), win)
				return
			}
			scratch.Tag = groupTabBody.Tag()
			scratch.Group = groupTabBody.Collect()
		}
		// SPEC 117 (Т4): вся правка одной записью — копия в m.Sources[i];
		// runtime-поля fetch'а берутся из живой записи, оконные тумблеры —
		// журналом enabledEdits (блокер 2 ревью W3).
		//
		// Узел контейнера пишется по СВОЕМУ адресу: строка-контейнер окну
		// узла не принадлежит, и запись её снимком снесла бы состав и
		// runtime fetch'а.
		// Главное Направление как цель detour (решение владельца 13.12.2026):
		// сохранение, после которого в нём не осталось бы ни одного сервера,
		// отклоняется — прежнее значение остаётся в модели.
		if refusal := mainDirectionRefusalForSave(presenter.Model(), editingNode, nodeLink, sourceIndex, &scratch, enabledEdits); refusal != "" {
			dialog.ShowError(errors.New(refusal), win)
			return
		}
		// Имя сервера одно на всех своих (NODE_LINK.md §3): занятое меняется
		// в окне, и Save повторяется уже с новым.
		if names := serverNamesForSave(presenter.Model(), editingNode, nodeLink, sourceIndex, &scratch); names != nil {
			raw := strings.TrimSpace(scratch.NodeTagOrLabel())
			if holder, taken := names.Holder(raw); taken {
				showNameTakenDialog(win, names, raw, holder, func(name string) {
					scratch.Tag = name
					doSave()
				})
				return
			}
		}
		var (
			affected     []string
			repointed    bool
			renamed      bool
			dereferenced bool
			stale        staleSelectionScope
		)
		if editingNode {
			newTag := strings.TrimSpace(scratch.Tag)
			// Сырой тег — идентичность узла В РАМКАХ контейнера (SPEC 112):
			// двух одинаковых там быть не может, и Save обязан отказать —
			// другого входа у переименования нет, и проверять больше негде.
			// Без этой проверки форма молча заводила второй узел с чужим
			// именем, а перепись ссылок уводила их на произвольный из двух.
			if newTag != "" && newTag != nodeTagAtOpen && nodeTagTakenInContainer(presenter.Model(), nodeLink, newTag) {
				dialog.ShowError(fmt.Errorf("%s", locale.Tf(
					"Tag %q is already taken in this container.", newTag)), win)
				return
			}
			renamed = nodeIdentityOwner && nodeTagAtOpen != "" && newTag != "" && newTag != nodeTagAtOpen
			// Д5, критерий A4: ручная правка тега — «ручной чих» по копии узла
			// подписки, и она разыменовывает её НЕМЕДЛЕННО, иначе следующая
			// заливка не нашла бы узел по прежнему сырому тегу и завела рядом
			// второй экземпляр. Разыменование по буферу — до записи в модель,
			// чтобы оно уехало туда одной записью вместе с правкой.
			if renamed {
				dereferenced = wizardbusiness.DereferenceNodeOrigin(&scratch.Node)
			}
			// SPEC 179, норма 2: до записи в модель — параметр каталога едет в той же
			// записи. Контейнер обеих сторон один: переименование состава не меняет.
			if renamed {
				if c := wizardbusiness.SourceByID(presenter.Model(), containerIDAtOpen); c != nil {
					wizardbusiness.FreezeTailscaleStateDirForNode(c, nodeTagAtOpen, c, &scratch.Node)
				}
			}
			applyNodeEditToModel(presenter, guiState, presenter.Model(), nodeLink, &scratch)
			// Переименование узла контейнера живёт ТОЛЬКО здесь: своей
			// команды Rename у списка узлов нет (обкатка заход 3), окно узла
			// открывается на эту же форму (showSourceEditWindowForNode).
			// Реестр переписи (SPEC 112) ведёт ссылки на новый адрес, а не
			// гасит их вслепую — узел никуда не делся, у него сменилось имя.
			if renamed {
				if mm := presenter.Model(); mm != nil {
					affected = wizardbusiness.RepointContainerNodeLinks(mm, containerIDAtOpen, nodeTagAtOpen, newTag)
					repointed = true
					if len(affected) > 0 {
						presenter.RefreshDNSListAndSelects()
					}
				}
			}
		} else {
			newRootTag := strings.TrimSpace(scratch.NodeTagOrLabel())
			renamed = nodeIdentityOwner && nodeTagAtOpen != "" && newRootTag != "" && newRootTag != nodeTagAtOpen
			// Ссылки на переименованный верхний узел переписываются на новое
			// имя (решение владельца 15.09.2026), поэтому имя обязано быть
			// свободным в корневом пространстве: занятое увело бы ссылки на
			// ЧУЖУЮ цель — Направление, свёртку или другой узел под тем же
			// именем (NODE_LINK.md §6 правило 3).
			if renamed && wizardbusiness.RootNodeTagTaken(presenter.Model(), newRootTag, nodeTagAtOpen) {
				dialog.ShowError(fmt.Errorf("%s", locale.Tf(
					"tag %q is already taken — directions, nodes and service outbounds share one namespace", newRootTag)), win)
				return
			}
			// SPEC 179, норма 2 для КОРНЕВОГО узла: тег-политики у корня нет, финальный
			// тег = сырой. До записи в модель: параметр каталога едет в той же записи.
			if nodeIdentityOwner && nodeTagAtOpen != "" {
				wizardbusiness.FreezeTailscaleStateDirForNode(nil, nodeTagAtOpen, nil, &scratch.Node)
			}
			affected = applySourceEditToModel(presenter, guiState, presenter.Model(), sourceIndex, &scratch, enabledEdits)
			repointed = len(affected) > 0
			// Верхний узел переименован — ссылки идут за ним тем же путём, что
			// у узла контейнера: узел никуда не делся, у него сменилось имя.
			// Порядок важен: сначала запись формы (тег уже новый), потом
			// перепись ссылок со СТАРОГО имени.
			if renamed {
				affected = repointRefsAfterRootNodeRename(presenter, guiState, nodeTagAtOpen, newRootTag)
				repointed = true
			}
			// SPEC 118 Т8: сменились финальные теги — ручной выбор в
			// селекторах живого ядра адресован прежними именами и собьётся на
			// умолчание. У окна узла спрашивать нечего: тег-политика и свёртка
			// принадлежат контейнеру, а его форму это окно не правит (прежде
			// сравнение scratch-узла с формой папки давало «различие» на
			// каждый Save и диалог всплывал впустую).
			stale = staleSelectionAfterEdit(tagShapeAtOpen, tagShapeOf(&scratch))
		}
		if renamed {
			// Финальный тег узла сменился — ручной выбор в селекторах живого
			// ядра адресован СТАРЫМ именем; переписать его лаунчер не может.
			stale.NodesRenamed = true
		}
		win.Close()
		if repointed && len(affected) > 0 {
			// Владелец окна — родительское, а не win: то закрывается прямо
			// сейчас, и диалог на нём умер бы вместе с ним, не показавшись.
			showNodeRefsRepointedDialog(parent, affected)
		}
		if dereferenced {
			notifyNodeDereferenced(parent, strings.TrimSpace(scratch.Tag))
		}
		if !stale.Empty() {
			showStaleSelectionDialog(parent, stale)
		}
	}
	buttonsRow := container.NewHBox(layout.NewSpacer(), cancelBtn, saveBtn)
	root := container.NewBorder(nil, buttonsRow, nil, nil, tabs)

	// fynetooltip layer обязателен для каждого окна — без него
	// ttwidget tooltips не работают в этом окне (fyne-tooltip пишет в логи
	// "no tool tip layer created for current overlay"). Главное окно и
	// Configurator wizard окно делают то же самое.
	win.SetContent(fynetooltip.AddWindowToolTipLayer(root, win.Canvas()))
	win.Resize(fyne.NewSize(880, 600))
	fynewidget.CenterOnScreen(win)
	syncFormFromModel()
	win.Show()
	presenter.UpdateChildOverlay()
}

// applyClearedNodeTag (SPEC 113-E) упразднён вместе со scratch-паттерном
// (SPEC 117): рабочая копия несёт Node.Tag напрямую, и очистка поля — такая
// же буферизованная правка, как любая другая; Save применяет её присваиванием
// копии целиком.

// repointRefsAfterRootNodeRename переписывает ссылки на верхний узел, чьё имя
// сменилось с oldTag на newTag, и возвращает имена задетых источников и
// записей.
//
// Решение владельца 15.09.2026: переименование верхнего узла ведёт ссылки за
// ним — detour, позиции цепочек, члены групп, цели правил, route.final, опции
// Направлений, переменные пресетов и detour DNS (business.RenameRootNodeRefs).
// Прежний сброс оставлял маршрут без хопа там, где узел никуда не делся.
//
// Правка ложится ПОСЛЕ записи формы, поэтому обновления вкладок повторяются:
// первая волна (afterSourceEditApplied) видела ссылки ещё на старом имени.
func repointRefsAfterRootNodeRename(
	presenter *wizardpresentation.WizardPresenter,
	guiState *wizardpresentation.GUIState,
	oldTag string,
	newTag string,
) []string {
	m := presenter.Model()
	if m == nil {
		return nil
	}
	affected := wizardbusiness.RenameRootNodeRefs(m, oldTag, newTag)
	if len(affected) == 0 {
		return nil
	}
	m.BumpRevision()
	m.PreviewNeedsParse = true
	wizardbusiness.InvalidateNodePool(m)
	wizardbusiness.InvalidateSourceNodeCounts(m)
	presenter.RefreshOutboundsConfiguratorList()
	presenter.ScheduleRefreshOutboundOptionsDebounced()
	presenter.RefreshDNSListAndSelects()
	presenter.MarkAsChanged()
	if guiState != nil && guiState.RefreshSourcesList != nil {
		guiState.RefreshSourcesList()
	}
	return affected
}

// showNodeRefsClearedDialog сообщает, какие ссылки погасли вместе с удалённым
// узлом (решение владельца 15.09.2026).
//
// Окно информирующее: удаление уже применено, отменять в нём нечего. Имена —
// источники, у которых погас detour, позиция или член группы, и записи,
// которые называли узел по имени (Направление теряет опцию; цель правила,
// route.final, detour DNS, переменная пресета и умолчание Направления
// остаются без цели — их правит пользователь).
//
// Ловушка Fyne (fyne-label-minwidth-trap): Label без Wrapping задаёт окну
// min-width своей строкой в одну линию — список из десятка имён растянул бы
// диалог на весь экран. Отсюда Wrapping и явный Resize у содержимого.
func showNodeRefsClearedDialog(parent fyne.Window, nodeTag string, affected []string) {
	if parent == nil || len(affected) == 0 {
		return
	}
	body := widget.NewLabel(locale.Tf(
		"Node %q was deleted. Links through it were removed, and anything that chose it as a target needs a new one. Affected: %s",
		nodeTag, strings.Join(affected, ", ")))
	body.Wrapping = fyne.TextWrapWord

	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 120))
	dialog.ShowCustom(locale.T("Links to the deleted node"), locale.T("OK"), content, parent)
}

// showContainerRefsClearedDialog — после удаления папки или подписки: какие
// группы ссылались на неё целиком и потеряли этого члена (SPEC 201).
func showContainerRefsClearedDialog(parent fyne.Window, name string, groups []string) {
	if parent == nil || len(groups) == 0 {
		return
	}
	body := widget.NewLabel(locale.Tf(
		"%q was deleted. Groups that linked to it as a whole lost that member: %s",
		name, strings.Join(groups, ", ")))
	body.Wrapping = fyne.TextWrapWord
	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 120))
	dialog.ShowCustom(locale.T("Links to the deleted source"), locale.T("OK"), content, parent)
}

// serverNamesForSave — имена, с которыми сверяется сохраняемый сервер; nil —
// сверять нечего: не сервер или узел подписки.
func serverNamesForSave(m *wizardmodels.WizardModel, editingNode bool, link wizardmodels.NodeLink, sourceIndex int, scratch *wizardmodels.Source) *wizardbusiness.ServerNames {
	if m == nil || scratch.Kind != wizardmodels.SourceKindServer {
		return nil
	}
	if !editingNode {
		return wizardbusiness.NamesForServer(m, sourceIndex, -1)
	}
	idx := wizardbusiness.SourceIndexByLink(m, link)
	if idx < 0 || idx >= len(m.Sources) || m.Sources[idx].Kind != corestate.SourceKindFolder {
		return nil
	}
	for j := range m.Sources[idx].Nodes {
		if m.Sources[idx].Nodes[j].Tag == link.Tag {
			return wizardbusiness.NamesForServer(m, idx, j)
		}
	}
	return nil
}

// nodeTagTakenInContainer — занят ли сырой тег другим узлом того же
// контейнера.
//
// Проверяется соседями по nodes[], а не корневым реестром: у узла контейнера
// финальный тег считает тег-политика папки, а уникальным обязан быть именно
// сырой — он и есть адрес узла в NodeLink. Сам переименовываемый узел из
// сравнения исключён (его прежний тег ещё лежит в модели по адресу link).
func nodeTagTakenInContainer(m *wizardmodels.WizardModel, link wizardmodels.NodeLink, tag string) bool {
	if m == nil || tag == "" {
		return false
	}
	idx := wizardbusiness.SourceIndexByLink(m, link)
	if idx < 0 || idx >= len(m.Sources) {
		return false
	}
	nodes := m.Sources[idx].Nodes
	for i := range nodes {
		if nodes[i].Tag == tag && nodes[i].Tag != link.Tag {
			return true
		}
	}
	return false
}

// showNodeRefsRepointedDialog сообщает, чьи ссылки ПЕРЕЕХАЛИ вслед за узлом —
// перенесённым или переименованным.
//
// Отдельный текст, а не showNodeRefsClearedDialog: там ссылки погасли вместе с
// узлом, здесь реестр переписи довёл их до нового адреса и ничего не потеряно.
// Сказать «links have been cleared» про удавшийся перенос значило бы отправить
// пользователя чинить целое.
//
// Ловушка Fyne (fyne-label-minwidth-trap): Label без Wrapping задаёт окну
// min-width своей строкой в одну линию — список имён растянул бы диалог.
func showNodeRefsRepointedDialog(parent fyne.Window, affected []string) {
	if parent == nil || len(affected) == 0 {
		return
	}
	body := widget.NewLabel(locale.Tf(
		"Nodes moved, so their tags changed. Links to them were updated in: %s",
		strings.Join(affected, ", ")))
	body.Wrapping = fyne.TextWrapWord

	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 120))
	dialog.ShowCustom(locale.T("Links updated"), locale.T("OK"), content, parent)
}

// showStaleSelectionDialog предупреждает о протухании ручного выбора в
// селекторах живого ядра (SPEC 118 Т8, features/directions.md §10).
//
// Тот же информирующий диалог, что у переписи ссылок при переименовании узла:
// правка уже сохранена, отменять в нём нечего, а выбор в cache.db — не наша
// собственность (переписать его лаунчер не может; у Remote-машины он вообще
// на другой машине).
//
// Ловушка Fyne (fyne-label-minwidth-trap): Label без Wrapping задаёт окну
// min-width своей строкой в одну линию.
func showStaleSelectionDialog(parent fyne.Window, stale staleSelectionScope) {
	if parent == nil || stale.Empty() {
		return
	}
	var lines []string
	if stale.NodesRenamed {
		lines = append(lines, locale.T("Tag prefix/postfix changed — every node of this source is renamed in the config."))
	}
	if len(stale.GroupTags) > 0 {
		lines = append(lines, locale.Tf("Group tags changed: %s.", strings.Join(stale.GroupTags, ", ")))
	}
	lines = append(lines, locale.T("A manual pick in a selector is remembered by the running core (cache.db) by tag, and the launcher cannot rewrite it: the affected selectors fall back to their default until you pick again. On a remote machine this applies to its own core."))

	body := widget.NewLabel(strings.Join(lines, "\n\n"))
	body.Wrapping = fyne.TextWrapWord

	content := container.NewVScroll(body)
	content.SetMinSize(fyne.NewSize(460, 160))
	dialog.ShowCustom(locale.T("Selector choices will reset"), locale.T("OK"), content, parent)
}

// firstNonEmpty — первая непустая строка из перечисленных.
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// showPendingEditDialog — вопрос о неприменённой правке редактора окна узла.
// Три кнопки в dialog.ShowConfirm не помещаются — окно собрано тем же
// приёмом, что диалог удаления папки (NewCustomWithoutButtons). Диалог
// закрывается ДО ответа: применение может показать свой вопрос или ошибку,
// и они не должны лечь под этот.
func showPendingEditDialog(win fyne.Window, message, applyLabel string, answer func(pendingEditChoice)) {
	body := widget.NewLabel(message)
	body.Wrapping = fyne.TextWrapWord
	var d *dialog.CustomDialog
	reply := func(c pendingEditChoice) func() {
		return func() {
			if d != nil {
				d.Hide()
			}
			answer(c)
		}
	}
	cancelBtn := widget.NewButton(locale.T("Cancel"), reply(pendingEditCancel))
	discardBtn := widget.NewButton(locale.T("Discard changes"), reply(pendingEditDiscard))
	applyBtn := widget.NewButton(applyLabel, reply(pendingEditApply))
	applyBtn.Importance = widget.HighImportance
	content := container.NewVBox(
		body,
		container.NewHBox(layout.NewSpacer(), cancelBtn, discardBtn, applyBtn),
	)
	d = dialog.NewCustomWithoutButtons(locale.T("Unsaved changes"), content, win)
	d.Resize(fyne.NewSize(480, 160))
	d.Show()
}
