// Package wizard содержит точку входа и координацию компонентов визарда конфигурации.
//
// Файл wizard.go содержит функцию ShowConfigWizard - главную точку входа визарда конфигурации.
// Она координирует создание всех компонентов визарда:
//   - Создание модели (WizardModel) и GUI-состояния (GUIState)
//   - Загрузку данных шаблона (TemplateData)
//   - Создание презентера (WizardPresenter), связывающего модель, GUI и бизнес-логику
//   - Создание табов (Source, Rules, Preview) и их содержимого
//   - Настройку обработчиков событий и навигации
//   - Инициализацию данных (загрузка конфигурации из файла, установка начальных значений)
//
// Визард следует архитектуре MVP (Model-View-Presenter):
//   - Model (models.WizardModel) - чистые бизнес-данные без GUI зависимостей
//   - View (GUIState + tabs/dialogs) - только GUI виджеты и их компоновка
//   - Presenter (WizardPresenter) - связывает модель и представление, координирует бизнес-логику
//
// Файл содержит высокоуровневую координацию всех компонентов визарда.
// Определяет жизненный цикл визарда (создание, инициализация, закрытие).
// Является единственным местом, где создаются все основные компоненты вместе.
//
// Используется в:
//   - core/ui/ui.go - вызывается при открытии визарда из главного окна приложения
//
// Координирует:
//   - models - создает WizardModel
//   - presentation - создает GUIState и WizardPresenter
//   - tabs - создает все три таба визарда
//   - dialogs - настраивает вызовы диалогов
//   - business - инициализирует загрузку конфигурации через presenter
package configurator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	fynetooltip "github.com/dweymouth/fyne-tooltip"

	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	corestate "singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/core/uiservice"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizarddialogs "singbox-launcher/ui/configurator/dialogs"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
	wizardtabs "singbox-launcher/ui/configurator/tabs"
)

// ShowConfigWizard opens the configuration wizard window.
//
// По одному окну на цель (SPEC 178): окно регистрируется в реестре
// UIService по ключу цели (TargetSpec.WizardWindowKey), повторный вызов для
// той же цели только фокусирует его, а Конфигуратор машины открывается рядом.
func ShowConfigWizard(parent fyne.Window) {
	showConfigWizardFor(parent, wizardtemplate.LocalTarget(), "", locale.T("This computer"))
}

// ShowConfigWizardOpenSource открывает Конфигуратор этого компьютера (или
// поднимает открытый) и сразу окно правки источника с тегом tag — кнопка
// «Open chain» баннера главного окна (SPEC 189). Источника нет — открыт
// только Конфигуратор.
func ShowConfigWizardOpenSource(parent fyne.Window, tag string) {
	ShowConfigWizard(parent)
	ac := core.GetController()
	if ac == nil || ac.UIService == nil {
		return
	}
	if e, ok := ac.UIService.WizardWindowFor(wizardtemplate.LocalTarget().WizardWindowKey()); ok && e.OpenSource != nil {
		e.OpenSource(tag)
	}
}

// ShowConfigWizardForMachine открывает визард, корневой на профиле КОНКРЕТНОЙ
// удалённой машины (SPEC 098 §2.4) — точка входа кнопки [Configure].
//
// Таргет задаётся здесь и дальше не выбирается: состояние читается из
// директории этой машины, Save пишет туда же, а собранный конфиг ложится в её
// config.json. Именно поэтому промах «собрал для одной, задеплоил на другую»
// становится невозможен — у машины просто нет другого файла.
//
// Платформа берётся из записи реестра, а не из состояния: это свойство
// машины, и второго источника правды у него быть не должно.
func ShowConfigWizardForMachine(parent fyne.Window, machine services.RemoteDaemon) {
	showConfigWizardFor(parent, machineTargetSpec(machine), machine.ResourceDir(), machine.Name)
}

// machineTargetSpec — таргет профиля машины из записи реестра. Общий для
// окна Мастера и сборки без окна (RebuildMachineConfig): второй экземпляр
// этой раскладки разошёлся бы с первым на первой же правке.
func machineTargetSpec(machine services.RemoteDaemon) wizardtemplate.TargetSpec {
	tgt := machine.Target()
	tgt.MachineID = machine.ID
	// Два каталога, и их нельзя путать: ResourceDir уезжает в конфиг (путь
	// НА МАШИНЕ), SrsLocalDir — где файл лежит у нас (проверка наличия и
	// источник для Deploy).
	tgt.ResourceDir = machine.ResourceDir()
	// SPEC 122: тот же довод, что у ResourceDir строкой выше — путь резолвит
	// ядро НА МАШИНЕ, и локальный `<DataDir>/bin/tailscale` там не
	// существует. Без этого узел tailnet уносил на роутер путь с нашего
	// Mac'а, и состояние оседало в каталоге, созданном от корня роутера.
	tgt.TailscaleStateDir = machine.TailscaleStateDir()
	tgt.SrsLocalDir = platform.GetRuleSetsDirFor(
		core.GetController().FileService.Layout.Data, constants.ConfigTargetRemote, machine.ID)
	// ResourceDir кешируется в реестре при каждом соединении (SPEC 063):
	// пути .srs в конфиге машины должны указывать в ЕЁ ресурс-стор, а не в
	// файловую систему лаунчера. Пусто, если с машиной ещё ни разу не
	// соединялись — тогда правила с наборами собрать нельзя, о чём Save
	// скажет явно.
	return tgt
}

// restoreMachineTargetFromState — платформа профиля машины после LoadState:
// id и каталоги из реестра (§5.8 — в файле их нет), а платформу и
// архитектуру пользователь мог переопределить на вкладке Target — его
// сохранённый выбор уважаем. Legacy-файлы без meta.target — реестр целиком.
func restoreMachineTargetFromState(target wizardtemplate.TargetSpec, stateFile *wizardmodels.WizardStateFile) wizardtemplate.TargetSpec {
	next := target.Normalized()
	if stateFile.Target == constants.ConfigTargetRemote {
		if s := strings.TrimSpace(stateFile.TargetPlatform); s != "" {
			next.GOOS = s
		}
		if s := strings.TrimSpace(stateFile.TargetArch); s != "" {
			next.GOARCH = s
		}
	}
	return next.Normalized()
}

// RebuildMachineConfig пересобирает config.json удалённой машины из её
// сохранённого состояния — тот же шаг, что Save Мастера этой машины
// (WriteRemoteConfig: разбор узлов, check, запись
// wizard_states/remote/<id>/config.json), только без окна. Нужен Save choice
// вкладки Network у Remote (SPEC 148 §3): другой сборки конфига машины нет.
//
// Машине конфиг не отправляется — как и после Save Мастера, доставка
// остаётся за Deploy config в строке машины. Возвращает путь записанного
// файла. Блокирующая — звать из горутины.
func RebuildMachineConfig(machineID string) (string, error) {
	ac := core.GetController()
	if ac == nil || ac.FileService == nil {
		return "", errors.New(locale.T("controller not available"))
	}
	machine, ok, err := services.NewRemoteRegistry(ac.FileService.Layout.Data).Get(machineID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("machine %q is not in the registry", machineID)
	}
	target := machineTargetSpec(machine)

	templateLoader := &wizardbusiness.DefaultTemplateLoader{}
	templateData, err := templateLoader.LoadTemplateData(ac.FileService.Layout)
	if err != nil {
		return "", err
	}
	model := wizardmodels.NewWizardModel()
	model.TemplateData = templateData
	model.DataDir = ac.FileService.Layout.Data
	model.Target = target.Normalized()
	model.SyncTemplateToTarget()
	model.ResourceDir = machine.ResourceDir()
	model.MachineID = target.MachineIDOrEmpty()
	// Окна нет: UpdateUI презентера без окна ничего не делает, диалоги
	// предела и отказа ядра идут на главное окно, как у Save при закрытии.
	presenter := wizardpresentation.NewWizardPresenter(model, &wizardpresentation.GUIState{}, templateLoader)
	stateStore := presenter.GetStateStore()
	if !stateStore.StateExists("") {
		return "", fmt.Errorf("machine %q has no saved state", machineID)
	}
	// Своя копия для записи о сборке: модель правит загруженное. Читается
	// первой: правка между чтениями оставит конфиг «устаревшим», а не наоборот.
	builtFrom, err := corestate.Load(platform.GetWizardStatePathFor(ac.FileService.Layout.Data, constants.ConfigTargetRemote, machineID))
	if err != nil {
		return "", err
	}
	stateFile, err := stateStore.LoadCurrentState()
	if err != nil {
		return "", err
	}
	if err := presenter.LoadState(stateFile); err != nil {
		return "", err
	}
	model.Target = restoreMachineTargetFromState(target, stateFile)
	model.SyncTemplateToTarget()
	presenter.InitializeTemplateState()
	if len(model.DNSServers) == 0 {
		wizardbusiness.ApplyWizardDNSTemplate(model)
	}
	wizardbusiness.ApplyDNSVarsFromSettingsToModel(model)

	// Корень состояния tailnet (путь НА МАШИНЕ, SPEC 122) ставить не нужно:
	// разбор узлов берёт его из model.Target этой сборки (SPEC 178), и окна
	// Конфигуратора других целей его не видят.
	return presenter.WriteRemoteConfig(builtFrom)
}

// showConfigWizardFor — общая точка обоих входов Мастера (Local и
// Remote → Configure). Всё, что делается до появления окна, обязано вести
// себя одинаково у обоих: раньше это было не так только потому, что
// автоскачивание шаблона жило в UI вкладки Local, а не здесь.
//
// subject — имя цели для заголовка окна («Local» или имя машины из записи
// реестра).
func showConfigWizardFor(parent fyne.Window, target wizardtemplate.TargetSpec, resourceDir, subject string) {
	ac := core.GetController()
	if ac == nil {
		return
	}
	// Корень состояния tailnet здесь больше не ставится (SPEC 178): разбор
	// узлов берёт его из model.Target своего окна, а глобал «с момента
	// открытия» при двух открытых окнах отдавал путь роутера и локальной
	// сборке.
	//
	// Окно этой цели уже открыто — только фокус. Окно ДРУГОЙ цели не мешает:
	// Конфигураторы Local и машин живут рядом.
	key := target.WizardWindowKey()
	if focusWizardWindow(ac, key) {
		return
	}

	// Шаблон читается ЗДЕСЬ, до всякой сборки окна, и его отсутствие больше
	// не является приговором: сначала пробуем скачать (тот же механизм, что
	// у кнопки на вкладке Local — wizardtemplate.EnsureTemplate), и только
	// реальный сбой скачивания даёт диалог «скачайте вручную» — теперь с
	// конкретной причиной, а не с «см. лог», которого в логе не было.
	//
	// Быстрый путь: файл на месте — открываем синхронно, как и раньше, без
	// мигания прелоадера.
	templateLoader := &wizardbusiness.DefaultTemplateLoader{}
	templateData, loadErr := templateLoader.LoadTemplateData(ac.FileService.Layout)
	if loadErr == nil {
		buildWizardWindow(ac, templateLoader, templateData, target, resourceDir, subject)
		return
	}
	templateFileName := wizardtemplate.GetTemplateFileName()
	debuglog.InfoLog("ConfigWizard: %s unreadable at %s (%v) — trying to download it",
		templateFileName, wizardtemplate.ResolveTemplate(ac.FileService.Layout).Path, loadErr)

	// Сеть — не на UI-потоке: сюда приходят из OnTapped кнопок Local и
	// Remote → Configure. Всё, что трогает виджеты после, идёт через fyne.Do.
	progress := showTemplateDownloadProgress(parent)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), wizardtemplate.DownloadTimeout)
		defer cancel()

		fetched, _, err := wizardtemplate.EnsureTemplate(ctx, ac.FileService.Layout, ac.GetURLBytes)

		fyne.Do(func() {
			if progress != nil {
				progress.Hide()
			}
			if err != nil {
				debuglog.ErrorLog("ConfigWizard: template download failed: %v", err)
				binDir := ac.FileService.Layout.Data.Bin()
				dialogs.ShowDownloadFailedManualWithReason(parent,
					locale.T("Config template failed to load"), err.Error(),
					wizardtemplate.GetTemplateURL(), binDir)
				if ac.UIService != nil && ac.UIService.UpdateConfigStatusFunc != nil {
					ac.UIService.UpdateConfigStatusFunc()
				}
				return
			}
			debuglog.InfoLog("ConfigWizard: template downloaded on demand — opening wizard")
			if ac.UIService != nil && ac.UIService.UpdateConfigStatusFunc != nil {
				ac.UIService.UpdateConfigStatusFunc()
			}
			// Пока качали, Мастер этой цели мог открыть кто-то ещё — второго
			// окна одной цели быть не должно (тот же инвариант, что и в
			// начале функции).
			if focusWizardWindow(ac, key) {
				return
			}
			buildWizardWindow(ac, templateLoader, fetched, target, resourceDir, subject)
		})
	}()
}

// focusWizardWindow поднимает уже открытое окно Конфигуратора цели key.
// false — окна этой цели нет. Только UI-поток.
func focusWizardWindow(ac *core.AppController, key string) bool {
	if ac.UIService == nil {
		return false
	}
	e, ok := ac.UIService.WizardWindowFor(key)
	if !ok {
		return false
	}
	e.Window.RequestFocus()
	return true
}

// showTemplateDownloadProgress показывает модальный прелоадер на время
// скачивания шаблона. Возвращает диалог (его обязан скрыть вызывающий) или
// nil, если родительского окна нет.
func showTemplateDownloadProgress(parent fyne.Window) dialog.Dialog {
	if parent == nil {
		return nil
	}
	bar := widget.NewProgressBarInfinite()
	// Wrapping обязателен: Label без переноса отдаёт всю строку как
	// min-width и раздувает диалог ([[fyne-label-minwidth-trap]]).
	label := widget.NewLabel(locale.T("Downloading config template…"))
	label.Wrapping = fyne.TextWrapWord
	// Ширину задаёт распорка, а не текст: с Wrapping у Label min-width
	// нулевая, и диалог схлопывается в полоску.
	spacer := canvas.NewRectangle(color.Transparent)
	spacer.SetMinSize(fyne.NewSize(280, 1))
	content := container.NewVBox(label, bar, spacer)
	d := dialog.NewCustomWithoutButtons(locale.T("Config Template"), content, parent)
	d.Show()
	return d
}

// buildWizardWindow собирает и показывает окно Мастера на уже загруженном
// шаблоне. Только UI-поток.
func buildWizardWindow(
	ac *core.AppController,
	templateLoader *wizardbusiness.DefaultTemplateLoader,
	templateData *wizardtemplate.TemplateData,
	target wizardtemplate.TargetSpec,
	resourceDir string,
	subject string,
) {
	// Create model and GUI state
	model := wizardmodels.NewWizardModel()
	guiState := &wizardpresentation.GUIState{}

	model.TemplateData = templateData
	model.DataDir = ac.FileService.Layout.Data
	// Таргет ставится ДО чтения состояния: от него зависит, из чьей
	// директории читать. Поставить его после загрузки значило бы прочитать
	// local-состояние и записать его в папку машины.
	model.Target = target.Normalized()
	model.SyncTemplateToTarget()
	model.ResourceDir = resourceDir
	model.MachineID = target.MachineIDOrEmpty()

	// Create new window for wizard. Размер и центрирование — в
	// initializeWizardContent, после SetContent (см. там).
	// Цель в заголовке (SPEC 178): окна Local и машин открыты рядом, и
	// одинаковый «Config Wizard» не отличить.
	wizardWindow := ac.UIService.Application.NewWindow(locale.Tf("Config Wizard — %s", subject))
	guiState.Window = wizardWindow

	// Create presenter
	presenter := wizardpresentation.NewWizardPresenter(model, guiState, templateLoader)
	windowKey := target.WizardWindowKey()
	if ac.UIService != nil {
		ac.UIService.SetWizardWindow(windowKey, uiservice.WizardWindowEntry{
			Window:            wizardWindow,
			FocusChildWindows: func() { presenter.RaiseChildWindow() },
			OpenSource: func(tag string) bool {
				return wizardtabs.OpenSourceEditorByTag(presenter, guiState, tag)
			},
			OpenLink: func(link string) { openLinkInWizard(presenter, guiState, link) },
		})
		// Notify UIService consumers that wizard state changed
		if ac.UIService.OnStateChange != nil {
			ac.UIService.OnStateChange()
		}
		// SPEC 160 §E: правка состояния через debug API при открытом окне —
		// попап «перечитать / оставить своё» вместо молчаливой перезаписи
		// следующим Save.
		stopWatchingState := watchExternalStateChanges(ac, presenter, wizardWindow)
		wizardWindow.SetOnClosed(func() {
			stopWatchingState()
			presenter.CancelDebouncedOutboundRefresh()
			fynetooltip.DestroyWindowToolTipLayer(wizardWindow.Canvas())
			// Снимается только свой ключ: окна других целей живут дальше.
			ac.UIService.RemoveWizardWindow(windowKey)
			if ac.UIService.OnStateChange != nil {
				ac.UIService.OnStateChange()
			}
		})
	}

	// Check if state.json exists and load it directly.
	//
	// SPEC 098: store корневится на директории таргета — для машины это её
	// папка. GetStateStore читает тот же model.Target, поэтому дальше
	// Save/Load/снапшоты автоматически остаются в её границах.
	fileServiceAdapter := &wizardbusiness.FileServiceAdapter{FileService: ac.FileService}
	stateStore := presenter.GetStateStore()

	// If state.json exists, load it directly without dialog
	if stateStore.StateExists("") {
		stateFile, err := stateStore.LoadCurrentState()
		if err != nil {
			debuglog.WarnLog("ShowConfigWizard: failed to load state.json: %v, falling back to config.json", err)
			// Fallback to config.json/template
			loadConfigFromFile(presenter, fileServiceAdapter, templateData, model, wizardWindow)
		} else {
			// Load state into model
			if err := presenter.LoadState(stateFile); err != nil {
				debuglog.WarnLog("ShowConfigWizard: failed to restore state: %v, falling back to config.json", err)
				// Fallback to config.json/template
				loadConfigFromFile(presenter, fileServiceAdapter, templateData, model, wizardWindow)
			} else {
				debuglog.InfoLog("ShowConfigWizard: loaded state from state.json")
				maybeShowMigrationReport(wizardWindow, stateFile,
					ac.FileService.Layout.Data.Bin())
			}
			// LoadState восстанавливает Target из meta файла. Для машины id и
			// каталоги всегда из реестра (§5.8 — их в файле нет и быть не
			// должно), а вот платформу юзер мог переопределить на вкладке
			// Target — его сохранённый выбор уважаем, иначе смена архитектуры
			// молча откатывалась бы на рапорт демона при каждом открытии.
			// Legacy-файлы без meta.target падают обратно на реестр целиком.
			if target.IsRemote() {
				model.Target = restoreMachineTargetFromState(target, stateFile)
				model.SyncTemplateToTarget()
			}
		}
	} else {
		// No state.json — для машины это первый заход. Профиль начинается с
		// ШАБЛОНА, а не с копии локального состояния: копирование притащило бы
		// чужие источники подписок, которых пользователь на роутер не
		// добавлял (SPEC 098 §2.3).
		//
		// Отдельной ветки не нужно: LoadConfigFromFile и так читает только
		// template (FileService у неё игнорируется) — имя осталось от времён,
		// когда она падала обратно на config.json.
		if target.IsRemote() {
			debuglog.InfoLog("ShowConfigWizard: no state for machine %q — starting from template", target.MachineID)
		}
		loadConfigFromFile(presenter, fileServiceAdapter, templateData, model, wizardWindow)
	}

	// Continue with wizard initialization
	// InitializeTemplateState вызывается внутри initializeWizardContent
	initializeWizardContent(presenter, guiState, wizardWindow, model, templateData)
	openPendingLinks()
}

// loadConfigFromFile загружает конфигурацию из config.json или шаблона (текущее поведение).
func loadConfigFromFile(presenter *wizardpresentation.WizardPresenter, fileService wizardbusiness.FileServiceInterface, templateData *wizardtemplate.TemplateData, model *wizardmodels.WizardModel, wizardWindow fyne.Window) {
	loadedConfig, parserConfigJSON, sourceURLs, err := wizardbusiness.LoadConfigFromFile(fileService, templateData)
	if err != nil {
		debuglog.ErrorLog("loadConfigFromFile: Failed to load config: %v", err)
		dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to load existing config"), err))
	}
	if loadedConfig {
		model.SourceURLs = sourceURLs
		// Сид из шаблона — мутация модели: производные результаты обязаны
		// перечитаться (features/state.md «Ревизия модели»).
		model.BumpRevision()
		// SPEC 117: сид шаблона парсится сразу в canonical
		// model.GlobalOutbounds — промежуточного model.ParserConfigJSON
		// больше нет. Если оставить пустым, на первом Save в state.json
		// уедут пустые connections.outbounds, и Rebuild сгенерирует
		// config.json без proxy-out / auto-proxy-out / других селекторов из
		// шаблона — sing-box упадёт с FATAL "default outbound not found:
		// proxy-out". Парсим JSON один раз, копируем outbounds в canonical.
		var parsed config.ParserConfig
		if err := json.Unmarshal([]byte(parserConfigJSON), &parsed); err != nil {
			debuglog.WarnLog("loadConfigFromFile: failed to parse template parser_config for GlobalOutbounds seed: %v", err)
		} else {
			model.GlobalOutbounds = append([]config.Direction(nil), parsed.ParserConfig.Outbounds...)
			debuglog.InfoLog("loadConfigFromFile: seeded %d global outbounds from template", len(model.GlobalOutbounds))
		}
	} else {
		// If we didn't load from template or config.json - show manual download dialog
		if model.TemplateData == nil || model.TemplateData.ParserConfig == "" {
			ac := core.GetController()
			binDir := ac.FileService.Layout.Data.Bin()
			debuglog.DebugLog("wizard: showing download failed manual (template missing)")
			dialogs.ShowDownloadFailedManual(wizardWindow, locale.T("Config template missing"), wizardtemplate.GetTemplateURL(), binDir)
			wizardWindow.Close()
			return
		}
	}
}

// initializeWizardContent инициализирует содержимое визарда (табы, кнопки и т.д.).
func initializeWizardContent(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, wizardWindow fyne.Window, model *wizardmodels.WizardModel, templateData *wizardtemplate.TemplateData) {
	// Initialize template state
	presenter.InitializeTemplateState()

	// DNS: LoadState already ran restoreDNS (merge + fill). Opening without state.json never calls it — build from template once.
	if len(model.DNSServers) == 0 {
		wizardbusiness.ApplyWizardDNSTemplate(model)
	}
	wizardbusiness.ApplyDNSVarsFromSettingsToModel(model)

	// Create tabs
	tabs, rulesTabItem := createWizardTabs(presenter, guiState)

	// Create buttons
	var currentTabIndex int = 0
	createWizardButtons(presenter, guiState, wizardWindow, tabs, &currentTabIndex)

	// Setup tab change handler
	setupTabChangeHandler(presenter, guiState, wizardWindow, tabs, rulesTabItem, model, &currentTabIndex)

	// Sync model to GUI after initial setup (Rules tab уже создана выше — без повторного пересоздания)
	presenter.SyncModelToGUIInitial()

	// Set initial window content
	setWindowContent(guiState, wizardWindow, tabs)

	// Размер задаётся только после SetContent: Resize берёт максимум из
	// заказанного и минимума содержимого. До содержимого окно открывалось
	// 620 в ширину, а полоса вкладок требует больше (~673 на семи вкладках) —
	// Fyne дотягивал окно на первом кадре, и оно дёргалось и съезжало
	// с центра. Центрирование тоже после — по итоговому размеру.
	//
	// Высота подбирается под доступную высоту экрана: на ноутбуках с logical
	// 1280×800 (типичный минимум для macOS 11 Big Sur) фиксированные 660px не
	// помещались — нижний край с навигационными кнопками уходил под Dock.
	// clampWizardSize ограничивает размер рабочей областью экрана.
	wizardWindow.Resize(clampWizardSize(fyne.CurrentApp(), 620, 660))
	fynewidget.CenterOnScreen(wizardWindow)

	// Close window via X
	guiState.RequestClose = func() { handleCloseButton(presenter, guiState, wizardWindow) }
	wizardWindow.SetCloseIntercept(guiState.RequestClose)

	wizardWindow.Show()
	// Лесенкой от главного окна: Конфигуратор меньше его и по центру экрана лёг бы
	// ровно внутрь его границ.
	if ui := presenter.Controller().UIService; ui != nil && ui.MainWindow != nil {
		fynewidget.CascadeWindow(wizardWindow, ui.MainWindow, ui.WizardWindowCount()-1)
	}
}

// createWizardTabs создает табы визарда.
// Возвращает контейнер табов и ссылки на Rules и Preview табы.
func createWizardTabs(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState) (*container.AppTabs, *container.TabItem) {
	// Tab order: Target → Sources → Outbounds → Rules → DNS → Settings → Files.
	//
	// Files — то, что уходит в файлы и приходит из них: собрать config.json,
	// посмотреть его и перенести настройки на другую машину. Прежняя вкладка
	// Preview пересобирала конфиг на каждое переключение ради текста, который
	// нужен изредка; здесь он открывается по кнопке в своём окне.
	// Target идёт ПЕРВЫМ (SPEC 097): он определяет платформу и роль целевой
	// машины, а от них зависит, какие поля вообще показывать дальше.
	// DNS goes AFTER Rules (per user request: DNS depends on which preset rules are active).
	// Вкладка Target нужна только удалённой машине: там задаются её платформа
	// и архитектура. Для локальной цель уже определена точкой входа (вкладка
	// Local главного окна вызывает ShowConfigWizard, Remote —
	// ShowConfigWizardForMachine с конкретной машиной), и переспрашивать её
	// внутри визарда незачем. Раздача в LAN для локальной цели живёт на
	// Settings — см. settingsVarVisible.
	showTargetTab := presenter.Model().Target.Normalized().IsRemote()
	var targetTabItem *container.TabItem
	if showTargetTab {
		targetTab := wizardtabs.CreateTargetTab(presenter)
		targetTabItem = container.NewTabItem(locale.T("Target"), targetTab)
	}
	sourcesTab := wizardtabs.CreateSourcesTab(presenter)
	sourcesTabItem := container.NewTabItem(locale.T("Sources"), sourcesTab)
	outboundsTab := wizardtabs.CreateDirectionsTab(presenter)
	outboundsTabItem := container.NewTabItem(locale.T("Directions"), outboundsTab)

	var tabs *container.AppTabs
	if targetTabItem != nil {
		tabs = container.NewAppTabs(targetTabItem, sourcesTabItem, outboundsTabItem)
	} else {
		tabs = container.NewAppTabs(sourcesTabItem, outboundsTabItem)
	}
	guiState.Tabs = tabs

	// Пока открыто дочернее окно, клик по Конфигуратору поднимает его.
	guiState.ChildWindowsOverlay = components.NewClickRedirect(func() { presenter.RaiseChildWindow() })
	guiState.ChildWindowsOverlay.Hide()

	var rulesTabItem *container.TabItem

	// Use ShowAddRuleDialog from wizard/dialogs directly
	// We need to create a wrapper that includes createRulesTab to avoid circular import
	var showAddRuleDialogWrapper func(*wizardpresentation.WizardPresenter, *wizardmodels.RuleState, int)
	// Define createRulesTabWrapper first (it depends on showAddRuleDialogWrapper)
	createRulesTabWrapper := func(p *wizardpresentation.WizardPresenter) fyne.CanvasObject {
		return wizardtabs.CreateRulesTab(p, showAddRuleDialogWrapper)
	}

	// Define showAddRuleDialogWrapper (it depends on createRulesTabWrapper)
	showAddRuleDialogWrapper = func(p *wizardpresentation.WizardPresenter, editRule *wizardmodels.RuleState, ruleIndex int) {
		wizarddialogs.ShowAddRuleDialog(p, editRule, ruleIndex, createRulesTabWrapper)
	}

	// Устанавливаем функцию создания вкладки Rules в презентер для возможности пересоздания после LoadState
	presenter.SetCreateRulesTabFunc(createRulesTabWrapper)

	if templateTab := wizardtabs.CreateRulesTab(presenter, showAddRuleDialogWrapper); templateTab != nil {
		rulesTabItem = container.NewTabItem(locale.T("Rules"), templateTab)
		guiState.OpenRulesLink = func(link string) {
			tabs.Select(rulesTabItem)
			wizardtabs.OpenRuleLink(presenter, link, showAddRuleDialogWrapper)
		}
		dnsTab := wizardtabs.CreateDNSTab(presenter)
		dnsTabItem := container.NewTabItem(locale.T("DNS"), dnsTab)
		settingsTab := wizardtabs.CreateSettingsTab(presenter)
		settingsTabItem := container.NewTabItem(locale.T("Settings"), settingsTab)
		// SPEC 115 §1: Files → «Итог». Вкладка перестала быть складом трёх
		// файловых действий и стала стадией сборки — имя обязано это
		// говорить, иначе пользователь не поймёт, почему вход на неё что-то
		// считает.
		finalTab := wizardtabs.CreateFinalTab(presenter, guiState)
		finalTabItem := container.NewTabItem(locale.T("Final"), finalTab)
		tabs.Append(rulesTabItem)
		tabs.Append(dnsTabItem)
		tabs.Append(settingsTabItem)
		tabs.Append(container.NewTabItem(locale.T("Mixins"), wizardtabs.CreateMixinsTab(presenter)))
		tabs.Append(finalTabItem)
	}

	return tabs, rulesTabItem
}

// createWizardButtons создает все кнопки визарда.
func createWizardButtons(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, wizardWindow fyne.Window, tabs *container.AppTabs, currentTabIndex *int) {
	// Create state management buttons
	createStateManagementButtons(presenter, guiState, wizardWindow)

	// Create navigation buttons
	createNavigationButtons(presenter, guiState, tabs, currentTabIndex)

	// Create Save button with progress bar
	createSaveButtonWithProgress(presenter, guiState)
}

// createStateManagementButtons создает кнопки управления состояниями.
func createStateManagementButtons(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, wizardWindow fyne.Window) {
	guiState.ReadButton = widget.NewButton(locale.T("Read"), func() {
		handleReadButton(presenter, wizardWindow)
	})
	guiState.ReadButton.Importance = widget.MediumImportance

	guiState.SaveAsButton = widget.NewButton(locale.T("Save As"), func() {
		if presenter.RaiseChildWindow() {
			return
		}
		handleSaveAsButton(presenter, wizardWindow)
	})
	guiState.SaveAsButton.Importance = widget.MediumImportance

	// Clone from — рядом с Read, потому что это его недостающая половина:
	// Read листает снапшоты СВОЕЙ машины (на свежей машине их нет), а Clone
	// приносит настройки с чужой.
	guiState.CloneFromButton = widget.NewButton(locale.T("Clone from…"), func() {
		handleCloneFromButton(presenter, wizardWindow)
	})
	guiState.CloneFromButton.Importance = widget.MediumImportance
}

// createNavigationButtons создает кнопки навигации (Prev, Next, Close).
// currentTabIndex передается по ссылке для обновления в обработчиках.
func createNavigationButtons(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, tabs *container.AppTabs, currentTabIndex *int) {
	guiState.CloseButton = widget.NewButton(locale.T("Close"), func() {
		handleCloseButton(presenter, guiState, guiState.Window)
	})

	guiState.PrevButton = widget.NewButton(locale.T("Prev"), func() {
		if *currentTabIndex > 0 {
			*currentTabIndex--
			tabs.Select(tabs.Items[*currentTabIndex])
		}
	})

	guiState.NextButton = widget.NewButton(locale.T("Next"), func() {
		if *currentTabIndex < len(tabs.Items)-1 {
			*currentTabIndex++
			tabs.Select(tabs.Items[*currentTabIndex])
		}
	})
	guiState.NextButton.Importance = widget.HighImportance
}

// createSaveButtonWithProgress создает кнопку Save с прогресс-баром.
func createSaveButtonWithProgress(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState) {
	guiState.SaveButton = widget.NewButton(locale.T("Save"), func() {
		debuglog.InfoLog("wizard: Save button clicked")
		if presenter.RaiseChildWindow() {
			return // Save закрывает Конфигуратор, как и крестик
		}
		presenter.SaveConfig()
	})
	guiState.SaveButton.Importance = widget.HighImportance

	// Create ProgressBar for Save button
	guiState.SaveProgress = widget.NewProgressBar()
	guiState.SaveProgress.Hide()
	guiState.SaveProgress.SetValue(0)

	// Set fixed size via placeholder (same as button)
	saveButtonWidth := guiState.SaveButton.MinSize().Width
	saveButtonHeight := guiState.SaveButton.MinSize().Height

	// Create placeholder to preserve size
	guiState.SavePlaceholder = canvas.NewRectangle(color.Transparent)
	guiState.SavePlaceholder.SetMinSize(fyne.NewSize(saveButtonWidth, saveButtonHeight))
	guiState.SavePlaceholder.Show()

	guiState.SaveStatusLabel = widget.NewLabel("")
	guiState.SaveStatusLabel.Hide()
}

// updateNavigationButtons обновляет контейнер кнопок в зависимости от текущего таба.
func updateNavigationButtons(guiState *wizardpresentation.GUIState, tabs *container.AppTabs, currentTabIndex int) {
	totalTabs := len(tabs.Items)

	// Create save button stack
	saveButtonStack := container.NewStack(
		guiState.SavePlaceholder,
		guiState.SaveButton,
		guiState.SaveProgress,
	)

	var buttonsContent fyne.CanvasObject
	if currentTabIndex == totalTabs-1 {
		// Last tab (Settings): Close, Save As on left, status label + Prev + Save on right
		buttonsContent = container.NewHBox(
			guiState.CloseButton,
			guiState.SaveAsButton,
			layout.NewSpacer(),
			guiState.SaveStatusLabel,
			guiState.PrevButton,
			saveButtonStack,
		)
	} else if currentTabIndex == 0 {
		// First tab: Close, Read on left, Next on right (Prev hidden)
		buttonsContent = container.NewHBox(
			guiState.CloseButton,
			guiState.ReadButton,
			guiState.CloneFromButton,
			layout.NewSpacer(),
			guiState.NextButton,
		)
	} else {
		// Middle tabs: Close on left, Prev and Next on right
		buttonsContent = container.NewHBox(
			guiState.CloseButton,
			layout.NewSpacer(),
			guiState.PrevButton,
			guiState.NextButton,
		)
	}
	guiState.ButtonsContainer = buttonsContent
}

// setupTabChangeHandler настраивает обработчик изменения табов.
func setupTabChangeHandler(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, wizardWindow fyne.Window, tabs *container.AppTabs, rulesTabItem *container.TabItem, model *wizardmodels.WizardModel, currentTabIndex *int) {
	// Initialize button container
	updateNavigationButtons(guiState, tabs, *currentTabIndex)

	// Ревизия последнего показа DNS. Ноль означает «ещё не показывали»:
	// первый заход перестраивает всегда — вкладка могла быть построена до
	// того, как модель дочитала источники.
	var lastDNSRevision uint64

	// Update buttons when switching tabs
	tabs.OnSelected = func(item *container.TabItem) {
		// Sync GUI to model before switching (без MarkAsChanged — иначе ложный «есть несохранённые» при переключении табов)
		presenter.MergeGUIToModel()

		// Update current tab index
		for i, tabItem := range tabs.Items {
			if tabItem == item {
				*currentTabIndex = i
				break
			}
		}

		// SPEC 104: валидации JSON при уходе с вкладки больше нет — редактор
		// убран, и править руками там нечего; отслеживать предыдущую
		// вкладку стало незачем.

		// Вкладка Направлений: перестроить список — конфигуратор читает
		// canonical (model.GlobalOutbounds) напрямую
		// (SPEC 117), пересборка структуры из JSON упразднена.
		if item.Text == locale.T("Directions") {
			if guiState.RefreshOutboundsConfiguratorList != nil {
				guiState.RefreshOutboundsConfiguratorList()
			}
		}

		// Счётчики узлов на вкладке Sources: узлы уже разобраны и лежат в
		// модели, счёт — проход по длинам, фон ему не нужен.
		if item.Text == locale.T("Sources") &&
			wizardbusiness.EnsureSourceNodeCounts(model) && guiState.RefreshSourcesList != nil {
			guiState.RefreshSourcesList()
		}

		// SPEC 115 §1: вход на «Итог» = запуск сборки в памяти. Именно вход,
		// а не кнопка: вкладка и есть стадия сборки, и требовать на ней
		// лишнего клика значило бы разрешить смотреть отчёт, которого никто
		// не строил.
		//
		// Кнопка Save гасится ДО запуска: пока сборка идёт, сохранять нечего,
		// а оставшаяся с прошлого захода открытая кнопка предлагала бы
		// сохранить итог, к которому отчёт на экране уже не относится.
		if item.Text == locale.T("Mixins") && guiState.RefreshMixins != nil {
			guiState.RefreshMixins()
		}

		if item.Text == locale.T("Final") {
			if guiState.SaveButton != nil {
				guiState.SaveButton.Hide()
			}
			if guiState.RunFinalBuild != nil {
				guiState.RunFinalBuild()
			}
		} else if guiState.SaveButton != nil {
			// Уходя с «Итога», кнопку возвращаем: на остальных вкладках она
			// не показывается вовсе (updateNavigationButtons кладёт её только
			// на последнюю), и оставить её скрытой значило бы получить пустое
			// место после следующего Save-гейта.
			guiState.SaveButton.Show()
		}

		// Правка источников бампает ревизию модели (через инвалидацию пула),
		// и вкладка DNS, чей показ старше этой ревизии, перестраивается при
		// заходе.
		if item.Text == locale.T("DNS") && lastDNSRevision != model.Revision {
			lastDNSRevision = model.Revision
			if guiState.RefreshDNSList != nil {
				guiState.RefreshDNSList()
			}
		}
		// LxBox §578: серверы и правила пресета с обходом узлов строятся по узлам эмиссии —
		// разбор нужен и вкладке DNS (после него список перерисуется).
		if item.Text == locale.T("DNS") {
			presenter.TriggerParseForPreview()
		}

		// Handle tab-specific actions
		if item == rulesTabItem {
			// Trigger async parsing to ensure outbounds are up-to-date
			presenter.TriggerParseForPreview()
			// Список целей у preset-строк — снимок availableOutbounds,
			// сделанный при постройке вкладки (rules_unified_rows.go::outSel).
			// RefreshOutboundOptions его не догоняет: она обходит только
			// guiState.RuleOutboundSelects, где живут legacy custom-rule
			// селекты, а inline-селекторы preset'ов туда не регистрируются.
			// Поэтому Направление, добавленное на соседней вкладке, не
			// появлялось в выпадашке до перезапуска приложения —
			// пересобираем вкладку целиком, как после правки самих правил.
			presenter.RefreshRulesTabAfterLoadState()
			// Refresh outbound options when switching to Rules tab
			presenter.RefreshOutboundOptions()
		}
		// Update navigation buttons
		updateNavigationButtons(guiState, tabs, *currentTabIndex)

		// Update window content
		setWindowContent(guiState, wizardWindow, tabs)
	}
}

// setWindowContent устанавливает содержимое окна визарда.
func setWindowContent(guiState *wizardpresentation.GUIState, wizardWindow fyne.Window, tabs *container.AppTabs) {
	content := container.NewBorder(
		nil,                       // top
		guiState.ButtonsContainer, // bottom
		nil,                       // left
		nil,                       // right
		tabs,                      // center
	)
	if guiState.ChildWindowsOverlay != nil {
		content = container.NewStack(content, guiState.ChildWindowsOverlay)
	}
	wizardWindow.SetContent(fynetooltip.AddWindowToolTipLayer(content, wizardWindow.Canvas()))
}

// handleReadButton обрабатывает нажатие кнопки "Read".
func handleReadButton(presenter *wizardpresentation.WizardPresenter, wizardWindow fyne.Window) {
	// Проверяем наличие несохранённых изменений
	if presenter.HasUnsavedChanges() {
		// Показываем диалог подтверждения
		dialog.ShowConfirm(locale.T("Confirmation"), locale.T("Current changes will be lost. Save current state?"),
			func(save bool) {
				if save {
					// Show "Save As" dialog. Только снимок: следом в модель
					// грузится другое состояние, «сделать текущим» тут не о чем.
					wizarddialogs.ShowSaveStateDialog(presenter, wizarddialogs.SaveStateDialogOptions{}, func(result wizarddialogs.SaveStateResult) {
						if result.Action == "save" {
							if err := presenter.SaveStateAs(result.Comment, result.ID); err != nil {
								dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to save state"), err))
								return
							}
							// Continue loading after saving
							loadStateFromRead(presenter, wizardWindow)
						}
					})
				} else {
					// Continue loading without saving
					loadStateFromRead(presenter, wizardWindow)
				}
			}, wizardWindow)
	} else {
		// Нет изменений - сразу загружаем
		loadStateFromRead(presenter, wizardWindow)
	}
}

// watchExternalStateChanges подписывает окно Конфигуратора на
// events.StateChanged о записях мимо окна (outsideWriteQuestion). Реагирует
// только на запись того же адресата, что редактирует окно (local или машина с
// тем же id), и показывает попап «Reload / Keep mine» — не больше одного на окно.
//
// Шина зовёт обработчик синхронно в горутине пишущего, поэтому
// попап уходит в UI-поток через fyne.Do. Возвращённый Cancel снимает
// подписку; звать из SetOnClosed окна (UI-поток).
func watchExternalStateChanges(
	ac *core.AppController,
	presenter *wizardpresentation.WizardPresenter,
	wizardWindow fyne.Window,
) events.Cancel {
	if ac == nil || ac.EventBus == nil {
		return func() {}
	}
	// popupOpen и closed трогаются только в UI-потоке (fyne.Do / OnClosed).
	popupOpen := false
	closed := false

	cancel := ac.EventBus.Subscribe(events.StateChanged, func(ev events.Event) {
		p, ok := ev.Payload.(events.StateChangedPayload)
		if !ok || outsideWriteQuestion(p.Source) == "" {
			return
		}
		fyne.Do(func() {
			if closed || popupOpen {
				return
			}
			// Адресат окна читается здесь, в UI-потоке, а не при подписке:
			// правка чужого профиля попапа не заслуживает.
			if p.Target != presenter.ConfigTarget() || p.MachineID != presenter.ConfigMachineID() {
				return
			}
			popupOpen = true
			d := dialog.NewConfirm(
				locale.T("Settings changed outside the Configurator"),
				outsideWriteQuestion(p.Source),
				func(reload bool) {
					popupOpen = false
					if closed {
						return
					}
					if !reload {
						switch p.Source {
						case events.StateSourceSavedState, events.StateSourceProfileCopy, events.StateSourceSnapshot:
							presenter.KeepWindowSources()
						default:
							if p.Replaced {
								presenter.KeepWindowSources()
							}
						}
						return
					}
					reloadStateIntoWindow(presenter, wizardWindow)
				}, wizardWindow)
			d.SetConfirmText(locale.T("Reload settings"))
			d.SetDismissText(locale.T("Keep mine"))
			d.Show()
		})
	})
	return func() {
		closed = true
		cancel()
	}
}

// outsideWriteQuestion — вопрос открытому окну о записи его состояния мимо
// окна, по источнику записи. "" — о такой записи окно не спрашивает.
func outsideWriteQuestion(source string) string {
	switch source {
	case events.StateSourceDebugAPI:
		return locale.T("The settings of this configuration were just changed through the debug API while this window is open.\n\nReload settings — read the saved settings into this window (unsaved edits made here are lost).\nKeep mine — leave this window as it is; the next Save will overwrite the external change.")
	case events.StateSourceNodeFix:
		return locale.T("A node's certificate settings were just changed from its Info window while this window is open.\n\nReload settings — read the saved settings into this window (unsaved edits made here are lost).\nKeep mine — leave this window as it is; the next Save will overwrite the change.")
	case events.StateSourceSavedState:
		return locale.T("Another saved state was just made current while this window is open.\n\nReload settings — read it into this window (unsaved edits made here are lost).\nKeep mine — leave this window as it is; the next Save will overwrite the state you switched to.")
	case events.StateSourceSnapshot:
		return locale.T("The changes made by the AI chat were just undone while this window is open.\n\nReload settings — read the restored settings into this window (unsaved edits made here are lost).\nKeep mine — leave this window as it is; the next Save will overwrite the restored settings.")
	case events.StateSourceProfileCopy:
		return locale.T("The settings of another machine were just copied into this configuration while this window is open.\n\nReload settings — read them into this window (unsaved edits made here are lost).\nKeep mine — leave this window as it is; the next Save will overwrite the copied settings.")
	case events.StateSourceAppSetting:
		return locale.T("A setting of this configuration was just changed in another window of the app while this window is open.\n\nReload settings — read the saved settings into this window (unsaved edits made here are lost).\nKeep mine — leave this window as it is; the next Save will overwrite the change.")
	}
	return ""
}

// reloadStateIntoWindow перечитывает state.json адресата окна в модель и GUI —
// та же последовательность, что у «Read → state.json» (loadStateFromRead).
func reloadStateIntoWindow(presenter *wizardpresentation.WizardPresenter, wizardWindow fyne.Window) {
	stateStore := presenter.GetStateStore()
	stateFile, err := stateStore.LoadCurrentState()
	if err != nil {
		dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to load state"), err))
		return
	}
	if err := presenter.LoadState(stateFile); err != nil {
		dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to restore state"), err))
		return
	}
	presenter.MarkAsSaved()
	presenter.SyncModelToGUI()
}

// loadStateFromRead загружает состояние через кнопку "Read".
// Использует ShowLoadStateDialog для выбора состояния.
func loadStateFromRead(presenter *wizardpresentation.WizardPresenter, wizardWindow fyne.Window) {
	wizarddialogs.ShowLoadStateDialog(presenter, func(result wizarddialogs.LoadStateResult) {
		if result.Action == "cancel" {
			return
		}
		if result.Action == "open" {
			handleOpenStateButton(presenter, wizardWindow)
			return
		}

		if result.Action == "new" {
			// "New" - инициализировать новое состояние из шаблона/config.json
			// Игнорируем все сохранённые состояния
			ac := core.GetController()
			fileServiceAdapter := &wizardbusiness.FileServiceAdapter{FileService: ac.FileService}
			model := presenter.Model()

			// Если TemplateData ещё не загружен, загружаем его
			if model.TemplateData == nil {
				templateLoader := &wizardbusiness.DefaultTemplateLoader{}
				templateData, err := templateLoader.LoadTemplateData(ac.FileService.Layout)
				if err != nil {
					// Страховочная ветка: окно Мастера не открывается без
					// шаблона (showConfigWizardFor его гарантирует, при
					// необходимости скачав), так что сюда попадают, только
					// если файл унесли из-под работающего окна. Причина —
					// текстом ошибки, а не «см. лог».
					binDir := ac.FileService.Layout.Data.Bin()
					debuglog.ErrorLog("wizard: template load on New failed: %v", err)
					dialogs.ShowDownloadFailedManualWithReason(wizardWindow,
						locale.T("Config template failed to load"), err.Error(),
						wizardtemplate.GetTemplateURL(), binDir)
					return
				}
				model.TemplateData = templateData
				model.SyncTemplateToTarget()
			}

			// Загружаем конфигурацию из config.json или шаблона
			loadConfigFromFile(presenter, fileServiceAdapter, model.TemplateData, model, wizardWindow)

			// Сбрасываем флаг изменений, так как это новая конфигурация
			presenter.MarkAsSaved()

			// Синхронизируем GUI
			presenter.SyncModelToGUI()
			return
		}

		// Загружаем выбранное состояние
		stateStore := presenter.GetStateStore()
		var stateFile *wizardmodels.WizardStateFile
		var loadErr error

		if result.SelectedID == "" {
			// Загружаем state.json
			stateFile, loadErr = stateStore.LoadCurrentState()
		} else {
			// Загружаем именованное состояние
			stateFile, loadErr = stateStore.LoadWizardState(result.SelectedID)
			if loadErr == nil {
				// Копируем в state.json
				if err := stateStore.SaveCurrentState(stateFile); err != nil {
					debuglog.WarnLog("loadStateFromRead: failed to copy state to state.json: %v", err)
				}
			}
		}

		if loadErr != nil {
			dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to load state"), loadErr))
			return
		}

		// Загружаем состояние в модель
		if err := presenter.LoadState(stateFile); err != nil {
			dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to restore state"), err))
			return
		}
		maybeShowMigrationReport(wizardWindow, stateFile,
			presenter.Model().DataDir.Bin())

		// Синхронизируем GUI
		presenter.SyncModelToGUI()
	})
}

// handleCloneFromButton — перенос настроек с другой машины на текущую.
//
// Три шага, и каждый отвечает на свой вопрос: откуда (список машин), что
// приедет (сводка), и только потом — применение. Клон заменяет состояние
// целиком, поэтому текущее сперва уходит в снапшот: откат существует и
// делается через Read, а не через «восстановите из бэкапа, если он был».
func handleCloneFromButton(presenter *wizardpresentation.WizardPresenter, wizardWindow fyne.Window) {
	ac := core.GetController()
	if ac == nil || ac.FileService == nil {
		return
	}
	dataDir := ac.FileService.Layout.Data

	// Машины реестра → строки списка. Платформа справочна: она свойство
	// машины (SPEC 098 §2.4) и клоном не переносится, но объясняет, что за
	// конфиг берём.
	var machines []wizardbusiness.CloneSource
	registry := services.NewRemoteRegistry(dataDir)
	list, err := registry.List()
	if err != nil {
		debuglog.WarnLog("clone: list machines: %v", err)
	}
	for _, d := range list {
		goos, goarch := d.GOOS, d.GOARCH
		platformLabel := ""
		if goos != "" || goarch != "" {
			platformLabel = fmt.Sprintf("%s/%s", goos, goarch)
		}
		machines = append(machines, wizardbusiness.CloneSource{
			MachineID: d.ID,
			Name:      d.Name,
			Platform:  platformLabel,
		})
	}

	sources := wizardbusiness.ListCloneSources(
		dataDir, machines, presenter.ConfigTarget(), presenter.ConfigMachineID())

	wizarddialogs.ShowCloneFromDialog(presenter, sources, func(res wizarddialogs.CloneFromResult) {
		if res.Action != "clone" {
			return
		}

		state, summary, loadErr := wizardbusiness.LoadCloneState(dataDir, res.Source)
		if loadErr != nil {
			dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to load state"), loadErr))
			return
		}

		wizarddialogs.ShowClonePreviewDialog(wizardWindow, res.Source, summary, func(ok bool) {
			if !ok {
				return
			}
			wizardbusiness.KeepOwnMachineVars(state, func(name string) (string, bool) {
				v, ok := presenter.Model().SettingsVars[name]
				return v, ok
			})
			applyClone(presenter, wizardWindow, res.Source, state)
		})
	})
}

// handleOpenStateButton («Open file…» в диалоге Read) загружает state.json
// (или снапшот) из другой папки данных — прежней portable-копии, которую
// перенос SPEC 135 не видит, — тем же путём, что Clone from: текущее уходит
// в снапшот (откат — Read), файл ложится на текущий таргет целиком и пишется
// на диск только по Save.
func handleOpenStateButton(presenter *wizardpresentation.WizardPresenter, wizardWindow fyne.Window) {
	fynewidget.PickNative(wizardWindow, func() (string, bool, error) {
		return platform.PickOpenFile(locale.T("Load state.json from another folder"), []string{"json"})
	}, func(path string, ok bool, err error) {
		if err != nil || !ok {
			if err == platform.ErrNativeDialogUnavailable {
				dialogs.ShowError(wizardWindow, fmt.Errorf("%s", locale.T("Native file dialog is unavailable. Install zenity or kdialog and try again.")))
			} else if err != nil {
				debuglog.WarnLog("wizard: open state dialog: %v", err)
			}
			return
		}
		state, err := corestate.Load(path)
		if err != nil {
			dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to load state"), err))
			return
		}
		// Имя и описание снапшота — свойство чужой папки, сюда не едут.
		state.ID, state.Comment = "", ""
		applyClone(presenter, wizardWindow, wizardbusiness.CloneSource{Name: path}, state)
		maybeShowMigrationReport(wizardWindow, state, presenter.Model().DataDir.Bin())
	})
}

// applyClone делает снапшот текущего состояния и применяет клон.
//
// Снапшот — не «на всякий случай», а единственный откат: клон затирает
// state.json машины, и без него отменить операцию было бы нечем.
// Не сохранился — не применяем: потерять настройки молча хуже, чем не
// выполнить действие.
func applyClone(presenter *wizardpresentation.WizardPresenter, wizardWindow fyne.Window,
	src wizardbusiness.CloneSource, state *wizardmodels.WizardStateFile) {
	snapshotID := corestate.BeforeCloneName(time.Now())
	if err := presenter.SaveStateAs(locale.Tf("before cloning from %s", src.Name), snapshotID); err != nil {
		debuglog.WarnLog("clone: snapshot %q failed: %v", snapshotID, err)
		dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w",
			locale.T("Could not save a snapshot of the current settings, so nothing was changed"), err))
		return
	}

	if err := presenter.ApplyClonedState(state); err != nil {
		dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to restore state"), err))
		return
	}

	dialog.ShowInformation(
		locale.T("Clone from"),
		locale.Tf("Settings copied from %s. Press Save to apply them to this machine; the previous state is saved as %s.",
			src.Name, snapshotID+".json"),
		wizardWindow)
}

// handleSaveAsButton обрабатывает нажатие кнопки "Save As".
//
// Два исхода по чекбоксу диалога (#122):
//   - «сделать текущим» (дефолт; без state.json — единственный вариант):
//     снимок <id>.json, затем обычный Save — state.json, dirty-маркеры,
//     авто-пересборка config.json (для remote-цели — её config), диалог
//     успеха, который и закрывает визард. Валидация — ДО записи снимка,
//     иначе при ошибке на диске оставался бы снимок без текущего состояния;
//   - снят: только снимок, текущее состояние не трогается — старое
//     поведение для «отложить вариант в сторону».
func handleSaveAsButton(presenter *wizardpresentation.WizardPresenter, wizardWindow fyne.Window) {
	wizarddialogs.ShowSaveStateDialog(presenter, wizarddialogs.SaveStateDialogOptions{OfferMakeCurrent: true}, func(result wizarddialogs.SaveStateResult) {
		if result.Action != "save" {
			return
		}
		if result.MakeCurrent && !presenter.ValidateSaveInput() {
			// Ошибка уже показана пользователю; снимок не пишем.
			return
		}
		if err := presenter.SaveStateAs(result.Comment, result.ID); err != nil {
			dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to save state"), err))
			return
		}
		if result.MakeCurrent {
			// Асинхронно: state.json → маркеры → rebuild → диалог «State
			// Saved», OK которого закрывает визард.
			presenter.SaveConfig()
			return
		}
		// Только снимок: закрываем визард после успешного сохранения
		wizardWindow.Close()
	})
}

// handleCloseButton обрабатывает закрытие визарда с проверкой изменений.
//
// Rebuild дёргается ТОЛЬКО на путях где есть успешный Save:
//   - In-wizard Save button → executeSaveOperation → auto-rebuild (см. presenter_save.go)
//   - Close dialog → Save → SaveCurrentState + rebuild
//
// Close без save (Discard / no-changes / SaveInProgress→Cancel) rebuild
// НЕ дёргает: state.json не менялся, config актуален относительно последнего
// сохранённого state'а. Если до этого был Save — rebuild уже сработал тогда.
func handleCloseButton(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, wizardWindow fyne.Window) {
	debuglog.InfoLog("handleCloseButton: called")

	// Дочернее окно правит модель этого Конфигуратора: закройся он первым,
	// Save в том окне ушёл бы в никуда.
	if presenter.RaiseChildWindow() {
		return
	}

	// Слить GUI→модель без MarkAsChanged: иначе ложное «есть изменения» из-за расхождений виджет/модель при закрытии
	presenter.MergeGUIToModel()

	if presenter.CloseWhenSaved() {
		return
	}

	// Cancel save operation if in progress. Правки, сделанные за время Save, в
	// него не попали — о них спрашивает вопрос ниже.
	if guiState.SaveInProgress && !presenter.HasUnsavedChanges() {
		debuglog.InfoLog("handleCloseButton: Save operation in progress, cancelling and closing")
		presenter.CancelSaveOperation()
		wizardWindow.Close()
		return
	}

	// Проверяем наличие несохранённых изменений
	hasChanges := presenter.HasUnsavedChanges()

	if hasChanges {
		// Создаем кастомный диалог с тремя кнопками: Save, Discard, Cancel
		messageLabel := widget.NewLabel(locale.T("Save changes before closing?"))

		var d dialog.Dialog

		saveButton := widget.NewButton(locale.T("Save"), func() {
			if d != nil {
				d.Hide()
			}
			// Save to state.json + материализация — тот же flow, что у
			// in-wizard Save (presenter.SaveConfig), но без progress UI:
			// окно всё равно закрывается. Развилка по цели живёт в
			// materializeAfterClose: удалённой машине пишется ЕЁ config.json,
			// локальной — пересобирается bin/config.json. Раньше тут
			// безусловно шёл локальный rebuild, и config.json машины
			// отставал от её state.json — Deploy уносил прошлую сборку.
			if err := presenter.SaveForClose(); err != nil {
				dialogs.ShowError(wizardWindow, fmt.Errorf("%s: %w", locale.T("Failed to save state"), err))
				return
			}
			presenter.CancelSaveOperation()
			wizardWindow.Close()
		})
		saveButton.Importance = widget.HighImportance

		discardButton := widget.NewButton(locale.TN(1, "Discard"), func() {
			if d != nil {
				d.Hide()
			}
			// Discard — несохранённые правки выкидываются, rebuild не нужен.
			presenter.CancelSaveOperation()
			wizardWindow.Close()
		})
		discardButton.Importance = widget.MediumImportance

		// Buttons container (без cancelButton - он будет через dismissText)
		buttonsRow := container.NewHBox(
			layout.NewSpacer(),
			saveButton,
			discardButton,
		)

		d = dialogs.NewCustom(locale.T("Confirmation"), messageLabel, buttonsRow, locale.T("Cancel"), wizardWindow)
		d.Show()
	} else {
		// Нет несохранённых правок — state на диске актуален. Если был Save
		// раньше в этом сеансе — rebuild уже сработал тогда. Закрываем без
		// дополнительных действий.
		wizardWindow.Close()
	}
}
