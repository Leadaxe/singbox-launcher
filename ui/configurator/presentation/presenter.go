// Package presentation содержит слой представления визарда конфигурации.
//
// Файл presenter.go определяет WizardPresenter - презентер, который связывает GUI и бизнес-логику.
//
// WizardPresenter:
//   - Реализует UIUpdater для обновления GUI из бизнес-логики
//   - Хранит модель (WizardModel) и GUI-состояние (GUIState)
//   - Синхронизирует данные между моделью и GUI (SyncModelToGUI, SyncGUIToModel, MergeGUIToModel)
//   - Управляет открытыми диалогами (OpenRuleDialogs)
//   - Координирует вызовы бизнес-логики и обновление GUI
//
// Также содержит утилиту SafeFyneDo для безопасного обновления GUI из других горутин.
// SafeFyneDo используется во всех методах презентера, которые обновляют Fyne виджеты.
//
// Презентер является единственной точкой взаимодействия между GUI (табы, виджеты) и бизнес-логикой,
// что обеспечивает четкое разделение ответственности и делает код тестируемым.
//
// Презентер - это центральный компонент архитектуры MVP (Model-View-Presenter).
// Он выделен в отдельный файл, так как является базовым структурным компонентом,
// на котором строятся все остальные методы презентера (разделены по файлам для организации кода).
//
// Используется в:
//   - wizard.go - создается при инициализации визарда и передается во все табы и диалоги
//   - tabs/*.go - все табы получают presenter для взаимодействия с моделью и бизнес-логикой
//   - dialogs/*.go - диалоги используют presenter для обновления модели и GUI
//   - presentation/*.go - все остальные файлы presentation расширяют функциональность WizardPresenter
package presentation

import (
	"sync"
	"time"

	"fyne.io/fyne/v2"

	"singbox-launcher/core"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/fynewidget"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// WizardPresenter связывает GUI и бизнес-логику визарда.
type WizardPresenter struct {
	model                  *wizardmodels.WizardModel
	guiState               *GUIState
	templateLoader         wizardbusiness.TemplateLoader
	openRuleDialogs        map[int]fyne.Window
	heldWindows            []fyne.Window                            // окна правки без накладки (HoldCloseWhileOpen)
	openViewWindow         fyne.Window                              // single View (source servers) window
	openOutboundEditWindow fyne.Window                              // single Outbound Edit/Add window
	edits                  uint64                                   // растёт с каждой правкой (MarkAsChanged)
	hasChanges             bool                                     // Отслеживает наличие несохранённых изменений
	createRulesTabFunc     func(*WizardPresenter) fyne.CanvasObject // Функция для создания вкладки Rules (устанавливается при инициализации)

	// outboundOptionsDebounce: отложенный RefreshOutboundOptions при частых правках JSON/prefix (ScheduleRefreshOutboundOptionsDebounced).
	outboundOptionsDebounceMu    sync.Mutex
	outboundOptionsDebounceTimer *time.Timer

	windowOrigin

	// draftOwner — окно, для чьей машины этот презентер собирает конфиг по
	// снимку (machineBuilder); nil — сам себе хозяин.
	draftOwner *WizardPresenter
	// builtFrom — настройки машины, из которых идёт сборка, отдельной от модели
	// копией (recordMachineBuild); nil — неизвестны.
	builtFrom *corestate.State
	// machineBuildMu — сборки конфига машины по очереди: файл у них один, и
	// последним в нём остаётся последний Save.
	machineBuildMu sync.Mutex

	// Только UI-поток. saving — Save, чья запись ещё идёт; closeWhenSaved —
	// окно просили закрыть, и оно закроется, когда запись кончится.
	saving         *pendingSave
	closeWhenSaved bool
	// quietParse — номер разбора, отложенного до паузы в правках
	// (parseWhenQuiet); сменился — прежний отменён.
	quietParse uint64
}

// NewWizardPresenter создает новый презентер визарда.
func NewWizardPresenter(model *wizardmodels.WizardModel, guiState *GUIState, templateLoader wizardbusiness.TemplateLoader) *WizardPresenter {
	presenter := &WizardPresenter{
		model:           model,
		guiState:        guiState,
		templateLoader:  templateLoader,
		openRuleDialogs: make(map[int]fyne.Window),
		hasChanges:      false,
	}
	return presenter
}

// Model возвращает модель визарда.
func (p *WizardPresenter) Model() *wizardmodels.WizardModel {
	return p.model
}

// GUIState возвращает GUI-состояние визарда.
func (p *WizardPresenter) GUIState() *GUIState {
	return p.guiState
}

// SetCreateRulesTabFunc устанавливает функцию для создания вкладки Rules.
// Вызывается при инициализации визарда для возможности пересоздания вкладки после LoadState.
func (p *WizardPresenter) SetCreateRulesTabFunc(createRulesTab func(*WizardPresenter) fyne.CanvasObject) {
	p.createRulesTabFunc = createRulesTab
}

// ConfigServiceAdapter возвращает адаптер ConfigService.
func (p *WizardPresenter) ConfigServiceAdapter() wizardbusiness.ConfigService {
	ac := core.GetController()
	if ac == nil {
		return nil
	}
	// Цель презентера едет в адаптер (SPEC 165): Refresh в Конфигураторе
	// машины закрепляет результат в файле ЕЁ состояния, а не в локальном.
	adapter := &wizardbusiness.ConfigServiceAdapter{CoreConfigService: ac.ConfigService}
	if m := p.Model(); m != nil {
		adapter.Target = m.Target.TargetOrLocal()
		adapter.MachineID = m.Target.MachineIDOrEmpty()
		if adapter.MachineID == "" {
			adapter.MachineID = m.MachineID
		}
	}
	return adapter
}

// TaildropDoubleCopyChoices — устройства для двойного копирования у узла этой
// цели. ok=false — жеста нет: удалённая машина или платформа без него.
func (p *WizardPresenter) TaildropDoubleCopyChoices(finalTag string) ([]corestate.TaildropPeer, bool) {
	if m := p.Model(); m == nil || m.Target.IsRemote() || !core.TaildropDoubleCopySupported() {
		return nil, false
	}
	ac := p.Controller()
	if ac == nil {
		return nil, true
	}
	return ac.TaildropDoubleCopyChoices(finalTag), true
}

// GroupNowDirect — выбран ли сейчас Direct в группе ядра этой цели
// (core.AppController.GroupNowDirect); не из потока окна.
func (p *WizardPresenter) GroupNowDirect(group string) bool {
	m := p.Model()
	if m == nil {
		return false
	}
	id := ""
	if m.Target.IsRemote() {
		if id = m.Target.MachineIDOrEmpty(); id == "" {
			id = m.MachineID
		}
		if id == "" {
			return false
		}
	}
	return p.Controller().GroupNowDirect(id, group)
}

// Controller возвращает AppController.
func (p *WizardPresenter) Controller() *core.AppController {
	return core.GetController()
}

// SafeFyneDo безопасно выполняет функцию в UI потоке Fyne.
// Проверяет, что window не nil, перед вызовом fyne.Do.
// Используется во всех методах презентера для безопасного обновления GUI из других горутин.
func SafeFyneDo(window fyne.Window, fn func()) {
	if window != nil {
		fyne.Do(fn)
	}
}

// UpdateUI безопасно обновляет UI элементы через SafeFyneDo.
// Инкапсулирует доступ к guiState.Window внутри презентера.
func (p *WizardPresenter) UpdateUI(fn func()) {
	SafeFyneDo(p.guiState.Window, fn)
}

// DialogParent returns the wizard window, or any open app window, for modal dialogs (e.g. DNS editor when guiState.Window is not set yet).
func (p *WizardPresenter) DialogParent() fyne.Window {
	if p.guiState != nil && p.guiState.Window != nil {
		return p.guiState.Window
	}
	app := fyne.CurrentApp()
	if app == nil {
		return nil
	}
	d := app.Driver()
	if d == nil {
		return nil
	}
	for _, w := range d.AllWindows() {
		if w != nil && w.Canvas() != nil {
			return w
		}
	}
	return nil
}

// Child windows contract:
//   - On open: Set*Window(win) + UpdateChildOverlay().
//   - On close: Clear*Window() + UpdateChildOverlay().
//   - View / Outbound Edit are single-instance — before creating a new one
//     check OpenViewWindow() / OpenOutboundEditWindow() and RequestFocus()
//     on the existing window instead of opening a duplicate.
//   - Rule dialogs use a map (`OpenRuleDialogs`) keyed by rule index; only
//     one is open at a time but the indexing is preserved so a re-open
//     reuses the same key.
//   - Editors that leave the tabs reachable (preset rule, DNS, Add server,
//     WARP) call HoldCloseWhileOpen instead: no overlay, only the close guard.
//
// See `docs/ARCHITECTURE.md` UIService entry for the relation with
// `WizardWindowEntry.FocusChildWindows`.

// OpenViewWindow returns the open View (source servers) window if any.
func (p *WizardPresenter) OpenViewWindow() fyne.Window { return p.openViewWindow }

// SetViewWindow registers the View window; call ClearViewWindow when it closes.
func (p *WizardPresenter) SetViewWindow(w fyne.Window) { p.openViewWindow = w }

// ClearViewWindow unregisters the View window.
func (p *WizardPresenter) ClearViewWindow() { p.openViewWindow = nil }

// OpenOutboundEditWindow returns the open Outbound Edit/Add window if any.
func (p *WizardPresenter) OpenOutboundEditWindow() fyne.Window { return p.openOutboundEditWindow }

// SetOutboundEditWindow registers the Outbound Edit window; call ClearOutboundEditWindow when it closes.
func (p *WizardPresenter) SetOutboundEditWindow(w fyne.Window) { p.openOutboundEditWindow = w }

// ClearOutboundEditWindow unregisters the Outbound Edit window.
func (p *WizardPresenter) ClearOutboundEditWindow() { p.openOutboundEditWindow = nil }

// HoldCloseWhileOpen — не давать закрыть Конфигуратор, пока открыто окно w:
// оно правит его модель. Накладку такое окно не поднимает — рядом с ним
// вкладки Конфигуратора остаются доступны. Занимает SetOnClosed окна.
func (p *WizardPresenter) HoldCloseWhileOpen(w fyne.Window) {
	p.heldWindows = append(p.heldWindows, w)
	w.SetOnClosed(func() {
		fynewidget.DestroyWindowToolTipLayer(w)
		for i, h := range p.heldWindows {
			if h == w {
				p.heldWindows = append(p.heldWindows[:i:i], p.heldWindows[i+1:]...)
				return
			}
		}
	})
}

// RaiseChildWindow поднимает открытое дочернее окно этого Конфигуратора.
// false — таких нет.
func (p *WizardPresenter) RaiseChildWindow() bool {
	child := p.openViewWindow
	if child == nil {
		child = p.openOutboundEditWindow
	}
	if child == nil {
		for _, w := range p.openRuleDialogs {
			if w != nil {
				child = w
				break
			}
		}
	}
	if child == nil && len(p.heldWindows) > 0 {
		child = p.heldWindows[len(p.heldWindows)-1]
	}
	if child == nil {
		return false
	}
	child.Show()
	child.RequestFocus()
	return true
}

// UpdateChildOverlay shows or hides the child-windows overlay based on open rule dialogs, View window, and Outbound Edit window.
func (p *WizardPresenter) UpdateChildOverlay() {
	if p.guiState == nil || p.guiState.ChildWindowsOverlay == nil {
		return
	}
	anyOpen := len(p.openRuleDialogs) > 0 || p.openViewWindow != nil || p.openOutboundEditWindow != nil
	if anyOpen {
		p.guiState.ChildWindowsOverlay.Show()
	} else {
		p.guiState.ChildWindowsOverlay.Hide()
	}
	p.guiState.ChildWindowsOverlay.Refresh()
}
