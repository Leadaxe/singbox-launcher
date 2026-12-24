// File source_edit_model.go — правка источника без виджетов: что за вид строки
// открыт в окне, чтение и запись полей рабочей копии, проверка имени и слияние
// правок в модель при Save.
package tabs

import (
	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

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

// linkRefusalForSave — отказ сохранения, если правка замкнёт круг или уведёт
// трафик не туда (wizardbusiness.LinkRefusal). Судится копия модели с правкой под
// прежними именами: ссылки на новое имя перепишет само переименование.
func linkRefusalForSave(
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
		node := edited.Node
		if live := wizardbusiness.NodeByLink(m, link); live != nil {
			node.Tag = live.Tag
		}
		after = wizardbusiness.ModelWithNodeEdit(m, link, node)
	} else {
		if sourceIndex < 0 || sourceIndex >= len(m.Sources) {
			return ""
		}
		// Состав контейнера — из живой записи, тумблеры окна поверх, как у
		// mergeEditedSourceIntoModel.
		live := &m.Sources[sourceIndex]
		probe := *edited
		if live.Tag != "" {
			probe.Tag = live.Tag
		}
		if probe.Replace != nil && live.Replace != nil {
			fold := *probe.Replace
			fold.Tag = live.Replace.Tag
			probe.Replace = &fold
		}
		probe.Nodes = append([]wizardmodels.Node(nil), m.Sources[sourceIndex].Nodes...)
		for tag, enabled := range enabledEdits {
			setNodeEnabled(&probe, tag, enabled)
		}
		after = wizardbusiness.ModelWithSourceEdit(m, sourceIndex, probe)
	}
	if after == nil {
		return ""
	}
	return wizardbusiness.LinkRefusal(m, after, true)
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
	presenter.SourcesChanged(wizardpresentation.SourcesChange{LaterOptions: true})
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

// firstNonEmpty — первая непустая строка из перечисленных.
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
