// Package tabs содержит UI компоненты для табов визарда конфигурации.
//
// Файл source_tab.go строит вкладку Sources: ввод URL, проверка, список
// источников. Обновление, удаление и окно серверов всех источников — в
// source_mutation.go, source_delete_dialogs.go и source_preview_all.go.
//
// Каждый таб визарда имеет свою отдельную ответственность и логику UI.
//
// Используется в:
//   - configurator.go - при создании окна конфигуратора вызывается CreateSourcesTab(presenter)
//
// Взаимодействует с:
//   - presenter - все действия пользователя (нажатия кнопок, ввод текста) обрабатываются через методы presenter
//   - business - AppendURLsToSources по кнопке Add; список источников из model.Sources (canonical v5)
package tabs

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/lxboxlink"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/warp"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizarddialogs "singbox-launcher/ui/configurator/dialogs"
	wizardmodels "singbox-launcher/ui/configurator/models"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	sourceHintText = "Supports subscription URLs (http/https) or direct links (vless://, vmess://, trojan://, ss://, hysteria://, hysteria2://, ssh://, wireguard://). For multiple links, use a new line for each."
)

// CreateSourcesTab creates the Sources tab UI (URLs, URL status and preview).
func CreateSourcesTab(presenter *wizardpresentation.WizardPresenter) fyne.CanvasObject {
	guiState := presenter.GUIState()
	// Новая вкладка — новый отсчёт состава для события новых строк (new_rows.go).
	resetSourceRows()
	const directLinksDocURL = "https://github.com/Leadaxe/singbox-launcher/blob/main/docs/Protocols.md"

	// Section 1: Subscription URL or Direct Links.
	//
	// Заголовка над полем нет намеренно (обкатка заход 3): он дословно
	// повторял плейсхолдер самого поля.
	guiState.SourceURLEntry = widget.NewMultiLineEntry()
	// Плейсхолдер называет ФОРМАТЫ, а не пример URL: заголовок над полем снят
	// (обкатка заход 3), и подпись «что сюда вставлять» осталась только здесь.
	// Перечень — виды тела из body_classify.go: URI-список, Xray-массив,
	// sing-box JSON (4 формы), INI wg-quick ([Interface]/[Peer],
	// BodyKindWGConf — вместе с AWG-полями Jc/Jmin/…/I1-I5) и Amnezia vpn://,
	// которое и стоит за «…».
	guiState.SourceURLEntry.SetPlaceHolder(
		locale.T("Subscription URL, Direct Links, JSON, WG/AWG INI, OpenVPN ..."))
	guiState.SourceURLEntry.Wrapping = fyne.TextWrapOff
	// No automatic application: URLs are applied only when the user clicks Add.
	guiState.SourceURLEntry.OnChanged = func(value string) {
		if guiState.SourceURLsProgrammatic {
			return
		}
		presenter.Model().PreviewNeedsParse = true
		presenter.MarkAsChanged()
	}

	// Подсказка о принимаемых форматах — ТУЛТИПОМ кнопки «?», а не строкой под
	// полем (обкатка заход 3: «в верхней части слишком много текста»). Три
	// строки перечисления схем занимали высоту постоянно, а нужны они один
	// раз — пока человек не понял, что сюда вставлять.
	//
	// Именно кнопка, а не само поле: `widget.Entry` тултипов не умеет
	// (fyne-tooltip даёт обёртки только для Button/Label/Check/Select и т.п.),
	// а заводить свой ttwidget.Entry ради подсказки — лишний виджет в дереве.
	// Клик по той же кнопке открывает документацию: наведение объясняет,
	// нажатие ведёт подробнее.
	//
	// Текст переключает applyFolderDrillChrome — между корнем, папкой и
	// подпиской, как раньше переключал текст метки.
	wireguardHelpButton := ttwidget.NewButtonWithIcon("", icons.Help, func() {
		if err := platform.OpenURL(directLinksDocURL); err != nil {
			dialog.ShowError(fmt.Errorf("failed to open docs: %w", err), guiState.Window)
		}
	})
	wireguardHelpButton.Importance = widget.LowImportance
	fynewidget.SetToolTipSafe(wireguardHelpButton, locale.T(sourceHintText))
	// Keep help button compact (single-symbol width) and pinned to the right.
	helpButtonCompact := container.NewGridWrap(fyne.NewSize(24, 24), wireguardHelpButton)
	// SPEC 116 W13 (обкатка Саши): вкладка умеет показывать не только корень,
	// но и состав ОДНОЙ папки — тем же списком, теми же строками. Состояние
	// живёт в замыкании вкладки, как и подсветка перехода из «Итога»: это
	// состояние ЭКРАНА, оно не имеет смысла ни для сборки, ни для сохранения и
	// не переживает пересоздание вкладки.
	drill := &folderDrillState{}

	// applyAddedSources runs the shared Add path: parse `text` (URI links /
	// vpn:// / [Interface]/[Peer] conf) into sources, refresh UI, clear the
	// field. Used by both the Add button and Add-from-file (SPEC 079).
	//
	// SPEC 116 W13: в режиме папки тот же текст едет НЕ в корень, а в открытую
	// папку — путь наполнения W6 (business.AppendNodesToFolder → тот же
	// parseSourceInput). Второго разбора здесь нет и быть не может (дыра Д6).
	// applyAddedSourcesNamed — тот же путь, но с именем для БЕЗЫМЯННЫХ узлов
	// (имя файла у импорта). В корне имя ставит RelabelLastSources, в папке —
	// ядро наполнения; здесь только развилка адреса.
	var applyAddedSourcesNamed func(text, defaultTag string)
	// addSourcesTo — в контейнер folderID ("" — корень): пока открыт выбор
	// файла, на вкладке успевают перейти в другую папку.
	// fieldText — что стояло в поле Add в начале действия: набранное позже
	// остаётся.
	var addSourcesTo func(folderID, text, defaultTag, fieldText string)
	applyAddedSources := func(text string) { applyAddedSourcesNamed(text, "") }
	applyAddedSourcesNamed = func(text, defaultTag string) {
		addSourcesTo(drill.folderID, text, defaultTag, guiState.SourceURLEntry.Text)
	}
	clearAddField := func(fieldText string) {
		if guiState.SourceURLEntry.Text != fieldText {
			return
		}
		guiState.SourceURLsProgrammatic = true
		guiState.SourceURLEntry.SetText("")
		guiState.SourceURLsProgrammatic = false
	}
	addNow := func(folderID, text, defaultTag, fieldText string) {
		presenter.MergeGUIToModel()
		if folderID != "" {
			// Заход 2: в режиме ПОДПИСКИ Add выключен целиком (поле, кнопка и
			// пункты ⋮). Тихий возврат — последний рубеж: если какой-то путь
			// всё же дошёл сюда, узел не должен уехать в состав, который
			// принадлежит провайдеру.
			if m := presenter.Model(); m == nil || !(&folderDrillState{folderID: folderID}).nodesAreFree(m.Sources) {
				return
			}
			if !applyAddedSourcesToFolderNamed(
				presenter, guiState, folderID, text, defaultTag) {
				return
			}
			clearAddField(fieldText)
			return
		}
		if !addRootSources(presenter, guiState, text, defaultTag) {
			return
		}
		// Clear the URL field after adding so the user can enter the next URL
		clearAddField(fieldText)
	}
	addSourcesTo = func(folderID, text, defaultTag, fieldText string) {
		// Ссылка lxbox:// (SPEC 220): сначала окно с тем, что она несёт.
		if lxboxlink.Is(text) {
			openPastedLink(guiState, text, func(content string) {
				addNow(folderID, content, defaultTag, fieldText)
			})
			return
		}
		askAccess(guiState.Window, text, func() { addNow(folderID, text, defaultTag, fieldText) })
	}

	// Add при пустом поле открывает форму «Add server»: вставлять нечего,
	// значит человек заводит сервер руками.
	var addServerAction func()
	addURLButton := widget.NewButton(locale.T("Add"), func() {
		if strings.TrimSpace(guiState.SourceURLEntry.Text) == "" {
			addServerAction()
			return
		}
		applyAddedSources(guiState.SourceURLEntry.Text)
	})

	// fyneFileOpen — in-app file dialog, used as the fallback when no native
	// dialog is available (Linux without zenity/kdialog).
	fyneFileOpen := func() {
		fileDialog := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, guiState.Window)
				return
			}
			if rc == nil {
				return // cancelled
			}
			defer func() { _ = rc.Close() }()
			text, rerr := wizardbusiness.ReadSourceFileText(rc)
			if rerr != nil {
				dialog.ShowError(rerr, guiState.Window)
				return
			}
			if text != "" {
				applyAddedSourcesNamed(text, wizardbusiness.TagFromFileName(rc.URI().Name()))
			}
		}, guiState.Window)
		fileDialog.SetFilter(storage.NewExtensionFileFilter([]string{".conf", ".ovpn", ".vpn", ".txt"}))
		fileDialog.Show()
	}

	// SPEC 079/082: WG/AWG configs are often shared as files (.conf with
	// [Interface]/[Peer], or .vpn with a vpn:// link). Open a native system file
	// dialog (SPEC 082); fall back to the in-app one where there's no native
	// dialog. The picked file's text goes through the same path as the Add field.
	addFromFileAction := func() {
		folderID, fieldText := drill.folderID, guiState.SourceURLEntry.Text
		fynewidget.PickNative(guiState.Window, func() (string, bool, error) {
			return platform.PickOpenFile(locale.T("Select a config file (.conf / .ovpn / .vpn / .txt)"), []string{"conf", "ovpn", "vpn", "txt"})
		}, func(path string, ok bool, err error) {
			if err == platform.ErrNativeDialogUnavailable {
				fyneFileOpen()
				return
			}
			if err != nil {
				dialog.ShowError(err, guiState.Window)
				return
			}
			if !ok {
				return // cancelled
			}
			f, oerr := os.Open(path)
			if oerr != nil {
				dialog.ShowError(oerr, guiState.Window)
				return
			}
			defer func() { _ = f.Close() }()
			text, rerr := wizardbusiness.ReadSourceFileText(f)
			if rerr != nil {
				dialog.ShowError(rerr, guiState.Window)
				return
			}
			if text != "" {
				addSourcesTo(folderID, text, wizardbusiness.TagFromFileName(path), fieldText)
			}
		})
	}

	// «Free community servers» — picker (LxBox-style): клик подставляет URL
	// из bin/get_free.json в поле SourceURLEntry, ничего не сохраняет в
	// state.json и не мутирует модель. Юзер сам нажимает Add.
	getFreeVPNAction := func() {
		wizarddialogs.ShowGetFreeVPNDialog(presenter)
	}

	// SPEC 084.1: «Add WARP» — генератор Cloudflare WARP. Регистрирует аккаунт и
	// отдаёт готовый wireguard://-URI в тот же Add-путь, что и ручная вставка.
	//
	// SPEC 191: вкладка Auto мастера — быстрый старт. Узлы ложатся в новую
	// папку WARP корня; в режиме папки быстрого старта нет (он заводит свою
	// папку, а не наполняет открытую).
	warpQuickAdd := func(folderID string, nodes []warp.QuickNode) (string, []string, error) {
		presenter.MergeGUIToModel()
		id, tags, err := wizardbusiness.AddWarpQuickStartNodes(presenter.Model(), folderID, nodes)
		if err == nil {
			presenter.SourcesChanged(wizardpresentation.SourcesChange{})
		}
		return id, tags, err
	}
	addWarpAction := func() {
		var quick wizarddialogs.WarpQuickStartAddFunc
		if !drill.active() {
			quick = warpQuickAdd
		}
		wizarddialogs.ShowAddWarpDialog(presenter, nil, applyAddedSources, quick, false)
	}

	// «Add server» — ручная форма: SOCKS5/HTTP по полям либо Source (любой
	// текст, который понимает Add). У этих схем полей мало, а у HTTP-прокси
	// ещё и нестандартный префикс (proxy-http://), который человеку негде
	// подсмотреть. Форма собирает вход и отдаёт в тот же путь Add; вручную
	// отредактированный JSON идёт своей веткой, чтобы сохраниться побайтово.
	addServerAction = func() {
		addFromForm := func(res wizarddialogs.AddServerResult) {
			presenter.MergeGUIToModel()
			// SPEC 116 W13: в режиме папки оба исхода формы едут в ПАПКУ, и
			// оба одним путём — ядром разбора (carveSingboxJSON узнаёт
			// одиночный outbound и кладёт его тело побайтово). Ровно так же
			// поступает та же форма в окне папки (folder_add_nodes.go:addServer).
			if drill.active() {
				// Заход 2: в подписку руками не льют — форма туда не доедет
				// (пункта в ⋮ нет), но проверка стоит и здесь: диалог
				// асинхронный, и режим мог смениться, пока он висел.
				if mm := presenter.Model(); mm == nil || !drill.nodesAreFree(mm.Sources) {
					return
				}
				text := strings.TrimSpace(res.Text)
				if len(res.ConfigJSON) > 0 {
					text = string(res.ConfigJSON)
				}
				applyAddedSourcesToFolderNamed(
					presenter, guiState, drill.folderID, text, strings.TrimSpace(res.Label))
				return
			}
			before := len(presenter.Model().Sources)

			if len(res.ConfigJSON) > 0 {
				if err := wizardbusiness.AppendManualConfigJSON(presenter, res.ConfigJSON, res.Label); err != nil {
					dialog.ShowError(locale.LocalErr(err), guiState.Window)
					return
				}
			} else {
				addRes, err := wizardbusiness.AppendURLsToSources(presenter, strings.TrimSpace(res.Text))
				if err != nil {
					dialog.ShowError(locale.LocalErr(err), guiState.Window)
					return
				}
				reportAddSourcesResult(guiState.Window, addRes)
				if addRes.Added() == 0 {
					return
				}
				wizardbusiness.RelabelLastSources(presenter, before, res.Label)
			}

			presenter.SourcesChanged(wizardpresentation.SourcesChange{})
		}
		wizarddialogs.ShowAddServerDialog(presenter, nil, func(res wizarddialogs.AddServerResult) {
			askAccessOfForm(guiState.Window, res, func() { addFromForm(res) })
		})
	}

	// SPEC 110: цепочка хопов — источник, а не Направление: она описывает
	// МАРШРУТ, а точка выбора между маршрутами это Направление. Создаётся
	// пустой и настраивается в своём окне: позиции ссылаются на узлы и
	// Направления, которых при создании может ещё не быть.
	addChainAction := func() {
		presenter.MergeGUIToModel()
		m := presenter.Model()
		m.Sources = append(m.Sources, corestate.Source{
			// Выданное имя — ТЕГ узла: на него сошлются фильтры и позиции.
			// Подпись остаётся пустой, и список показывает тег, пока
			// пользователь не задаст своё отображаемое имя.
			Node: corestate.Node{Kind: corestate.SourceKindChain, Enabled: true},
			ID:   corestate.MakeULID(),
		})
		m.Sources[len(m.Sources)-1].Tag = wizardbusiness.NextChainLabel(m.Sources)
		presenter.SourcesChanged(wizardpresentation.SourcesChange{})
		// Сразу открываем окно правки: пустая цепочка бесполезна — без
		// позиций она даже в конфиг не пойдёт. У подписки иначе (URL уже
		// введён, настраивать нечего), а здесь создание и настройка — одно
		// действие, и оставить пользователя перед пустой строкой значит
		// заставить искать, где её заполняют.
		idx := len(m.Sources) - 1
		showSourceEditWindow(presenter, guiState, guiState.Window, idx, m.Sources[idx].Label)
	}

	// SPEC 201: «Add auto group» — корневой узел-группа из ссылок. Как и
	// цепочка, создаётся и сразу открывается: пустая группа в конфиг не идёт.
	addGroupAction := func() {
		presenter.MergeGUIToModel()
		m := presenter.Model()
		m.Sources = append(m.Sources, corestate.Source{
			Node: corestate.Node{
				Kind: corestate.SourceKindAuto, Enabled: true,
				Group: &corestate.AutoGroup{
					GroupType: "urltest",
					// Режим по умолчанию — priority failover: ради своего
					// порядка запасных маршрутов группу и собирают руками.
					Strategy: corestate.AutoStrategy{Mode: stateedit.NewGroupMode},
				},
			},
			ID: corestate.MakeULID(),
		})
		m.Sources[len(m.Sources)-1].Tag = wizardbusiness.NextGroupLabel(m.Sources)
		presenter.SourcesChanged(wizardpresentation.SourcesChange{})
		idx := len(m.Sources) - 1
		showSourceEditWindow(presenter, guiState, guiState.Window, idx, m.Sources[idx].Label)
	}

	// SPEC 116 этап 3 (сценарий С1): «Add folder» — пустой контейнер под
	// собственные узлы пользователя. Папка создаётся ПУСТОЙ и окно правки
	// НЕ открывается: в отличие от цепочки, пустая папка — законное
	// состояние (её наполняют потом, узел за узлом), и открывать форму
	// значило бы требовать настройки там, где настраивать нечего.
	//
	// Конструктор — существующий corestate.NewFolderSource: он же минтит
	// ULID, а ULID у папки единственная идентификация (на него смотрит
	// NodeLink.FolderID). Своего создания папки не заводить.
	var addFolderNamed func(name string)
	//
	// Имя спрашивается окошком (жалоба владельца 11.12.2026, паритет с L×Box):
	// предложенное «Folder N» стоит выделенным, Enter его оставляет, Cancel
	// папку не создаёт.
	addFolderAction := func() {
		presenter.MergeGUIToModel()
		m := presenter.Model()
		if m == nil {
			return
		}
		showFolderNameDialog(guiState.Window, locale.T("New folder"), locale.T("Create"),
			wizardbusiness.NextFolderName(m.Sources), func(name string) {
				addFolderNamed(name)
			})
	}
	addFolderNamed = func(name string) {
		presenter.MergeGUIToModel()
		m := presenter.Model()
		if m == nil {
			return
		}
		folder := corestate.NewFolderSource(name)
		m.Sources = append(m.Sources, folder)
		// Созданная папка ОТКРЫВАЕТСЯ сразу (обкатка заход 3): её заводят,
		// чтобы тут же наполнить, и лишний клик по строке был работой на
		// пустом месте. drill.enter только меняет состояние — список
		// перерисовывает SourcesChanged ниже.
		drill.enter(folder.ID)
		presenter.SourcesChanged(wizardpresentation.SourcesChange{})
	}

	// Limit width and height of URL input field (3 lines)
	// Wrap MultiLineEntry in Scroll container to show scrollbars; right gutter for scrollbar strip
	urlURIGutter := components.NewScrollGutter()
	urlEntryScrollInner := container.NewBorder(nil, nil, nil, urlURIGutter, guiState.SourceURLEntry)
	urlEntryScroll := container.NewScroll(urlEntryScrollInner)
	urlEntryScroll.Direction = container.ScrollBoth
	// Прямоугольник задаёт МИНИМУМ (три строки), а не фиксированную высоту:
	// поле живёт в половине VSplit и обязано расти вместе с ней. Раньше тот
	// же Stack держал ровно 60px — при перетаскивании полоски росла половина,
	// а скролл внутри оставался прежним, и поле визуально не увеличивалось.
	//
	// Stack растягивает ВСЕ свои элементы по размеру контейнера, поэтому
	// скролл занимает всю выданную высоту, а прямоугольник продолжает
	// работать нижней границей через MinSize.
	urlEntrySizeRect := canvas.NewRectangle(color.Transparent)
	urlEntrySizeRect.SetMinSize(fyne.NewSize(0, 60)) // ~3 строки (≈20px на строку)
	urlEntryWithSize := container.NewStack(
		urlEntrySizeRect,
		urlEntryScroll,
	)

	// Header row: label on the left; the three add-source actions (Add WARP,
	// Add from file, Free community servers) hidden behind a compact ⋮ overflow
	// menu (same pattern as ui/traffic/toolbar.go) so the header stays clean.
	var overflowBtn *ttwidget.Button
	overflowBtn = fynewidget.NewIconButton(theme.MoreVerticalIcon(), locale.T("More actions"), func() {
		var items []*fyne.MenuItem
		if drill.active() {
			// SPEC 116 W13, режим папки: остаются ровно те пункты, чей
			// результат — УЗЕЛ, и они кладут его в открытую папку (тот же
			// состав, что у «Add nodes…» в окне папки). «Add folder» и «Add
			// hop chain» создают КОНТЕЙНЕР и Source корня: показывать их,
			// глядя внутрь папки, значило бы предложить действие, результат
			// которого пользователь тут же не увидит (вложенных папок нет —
			// features/sources.md). «Free community servers» подставляет
			// подписочный URL, а подписка в папку не кладётся.
			//
			// Заход 2: в режиме ПОДПИСКИ не остаётся ни одного — её состав
			// принадлежит провайдеру, и любой из этих пунктов положил бы узел,
			// который унесёт первое же обновление. Меню при этом не
			// показывается вовсе: пустая рамка под курсором читается как сбой.
			mm := presenter.Model()
			if mm == nil || !drill.nodesAreFree(mm.Sources) {
				return
			}
			// Механика наполнения папки берётся целиком из её окна
			// (folder_add_nodes.go) — второй не заводим: drill-down не должен
			// знать про наполнение папки меньше, чем окно папки.
			var fill *folderAddNodes
			if idx := folderDrillIndex(mm.Sources, drill.folderID); idx >= 0 {
				ops := newFolderDrillNodeOps(presenter, guiState, idx, mm.Sources[idx].Kind)
				fill = newFolderAddNodes(ops, guiState.Window)
			}
			// «Add from file» в папке — МУЛЬТИВЫБОР, как в окне папки
			// (features/sources.md §«Наполнение папки» п.1): каждый файл —
			// свои узлы со своим именем. Раньше здесь стоял одиночный пикер
			// вкладки Sources, и панель не давала выделить второй файл.
			addFromFile := addFromFileAction
			if fill != nil {
				addFromFile = fill.addFromFiles
			}
			items = []*fyne.MenuItem{
				fyne.NewMenuItem(locale.T("Add server"), addServerAction),
				fyne.NewMenuItem(locale.T("Add WARP"), addWarpAction),
				fyne.NewMenuItem(locale.T("Add from file"), addFromFile),
			}
			// Обкатка заход 3: «Fill from subscription…» — ТОТ ЖЕ пункт, что
			// в окне папки (folder_fill_from_sub.go). Без него на попытку
			// вставить URL подписки прямо в папку drill-down отвечал отказом,
			// не показав законного пути.
			if fill != nil {
				items = append(items,
					fyne.NewMenuItemSeparator(),
					fyne.NewMenuItem(locale.T("Fill from subscription…"),
						fill.showFillFromSubscriptionDialog),
				)
			}
		} else {
			items = []*fyne.MenuItem{
				// SPEC 116 §O6: «Add folder» первым пунктом — папка это
				// контейнер, в который потом кладут всё остальное из этого же
				// меню; порядок читается как «сначала куда, потом что».
				fyne.NewMenuItem(locale.T("Add folder"), addFolderAction),
				fyne.NewMenuItem(locale.T("Add server"), addServerAction),
				fyne.NewMenuItem(locale.T("Add hop chain"), addChainAction),
				fyne.NewMenuItem(locale.T("Add auto group"), addGroupAction),
				fyne.NewMenuItem(locale.T("Add WARP"), addWarpAction),
				fyne.NewMenuItem(locale.T("Add from file"), addFromFileAction),
				fyne.NewMenuItem(locale.T("Free community servers"), getFreeVPNAction),
			}
		}
		menu := fyne.NewMenu("", items...)
		pop := widget.NewPopUpMenu(menu, guiState.Window.Canvas())
		pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(overflowBtn)
		pop.ShowAtPosition(fyne.NewPos(pos.X, pos.Y+overflowBtn.MinSize().Height))
	})
	// URL field: [entry .......] [Add] [⋮] [?]. Все кнопки строки ввода стоят
	// рядом справа от поля.
	//
	// Заголовка над полем больше нет (обкатка заход 3): «Subscription URL,
	// Direct Links or sing-box JSON:» слово в слово повторял плейсхолдер того
	// же поля, а строку высоты занимал постоянно. Подсказка о форматах уехала
	// в тултип поля, «?» — сюда же, к остальным кнопкам.
	addCluster := container.NewHBox(
		container.NewCenter(addURLButton),
		container.NewCenter(overflowBtn),
		container.NewCenter(helpButtonCompact),
	)
	urlEntryRow := container.NewBorder(
		nil, nil,
		nil,
		addCluster,
		urlEntryWithSize,
	)

	// Без VBox: он выдаёт детям РОВНО их MinSize и не растягивает по высоте —
	// половина VSplit росла, а строка ввода внутри оставалась в три строки.
	// Border-строка сама занимает всю выданную высоту, кнопки Add/⋮/? при
	// этом прижаты вправо и по высоте не тянутся (они в Center).
	urlContainer := urlEntryRow

	// Section 2: Sources list (based on ParserConfig.ParserConfig.Proxies)
	sourcesLabel := widget.NewLabel(locale.T("Sources"))
	sourcesLabel.Importance = widget.MediumImportance
	// Шапка секции сменная (обкатка заход 3): в корне — «Sources», в режиме
	// контейнера — закреплённая кликабельная строка возврата «← Подписка: имя».
	// Первой строкой списка она была плоха тем, что уезжала за прокрутку
	// вместе с составом — «где я» пропадало с экрана.
	sourcesTitleSwap := container.NewVBox(sourcesLabel)

	sourcesBox := container.NewVBox()

	// Объявлена здесь, а не рядом со своей шапкой: пересборка списка гасит её
	// в режиме папки (SPEC 116 W13), а замыкание не может сослаться на
	// переменную, объявленную ниже.
	previewAllBtn := widget.NewButton(locale.T("Preview all servers…"), func() {
		showSourcePreviewAllWindow(presenter)
	})

	// SPEC 115 §3: какой источник подсвечен переходом из отчёта «Итога» и
	// какая строка его несёт. Живут в замыкании вкладки, а не в модели:
	// подсветка — состояние ЭТОГО экрана, оно не переживает пересоздание
	// вкладки и не имеет смысла ни для сборки, ни для сохранения.
	revealedSourceID := ""
	var revealedRow fyne.CanvasObject

	// SPEC 109: перетаскивание вместо ↑/↓ — тот же механизм, что на Rules,
	// DNS и Направлениях. Порядок источников — обычный порядок слайса
	// model.Sources; на конфиг он не влияет (узлы собираются из всех
	// включённых подписок), но определяет вид списка и нумерацию
	// префиксов по умолчанию.
	// SPEC 116 W13: в режиме папки ТОТ ЖЕ захват переставляет узлы ВНУТРИ
	// папки (механика W5 — previewNodeOps.applyReorder), а не источники.
	// Второй группы перетаскивания не заводим: список один, и две группы на
	// один VBox спорили бы за полосы строк. Порядок m.Sources режим не трогает
	// вовсе — выход возвращает корень ровно таким, каким он был.
	var folderDrillReorder func(from, to int)
	dragGroup := fynewidget.NewDragReorderGroup(func(from, to int) {
		if drill.active() {
			if folderDrillReorder != nil {
				folderDrillReorder(from, to)
			}
			return
		}
		m := presenter.Model()
		if m == nil || from < 0 || from >= len(m.Sources) || to < 0 || to >= len(m.Sources) || from == to {
			return
		}
		// Перестановка через копию: срез с обрезанным cap (m.Sources[:from:from])
		// не даёт append переписать хвост исходного слайса, на который могли
		// остаться ссылки в уже построенных строках.
		moved := m.Sources[from]
		rest := append(m.Sources[:from:from], m.Sources[from+1:]...)
		out := make([]corestate.Source, 0, len(m.Sources))
		out = append(out, rest[:to]...)
		out = append(out, moved)
		out = append(out, rest[to:]...)
		m.Sources = out
		presenter.SourcesChanged(wizardpresentation.SourcesChange{})
	})

	// Пересборка списка зовётся изнутри самой себя (строка папки и строка
	// возврата переключают режим и тут же перерисовываются), поэтому имя
	// объявлено вперёд: замыкание не может сослаться на переменную, которой
	// ещё нет.
	var refreshSourcesList func()
	refreshSourcesListRef := func() {
		if refreshSourcesList != nil {
			refreshSourcesList()
		}
	}
	// Прокрутка списка. Указатель, потому что сам VScroll создаётся ниже (ему
	// нужен собранный sourcesBox), а сбрасывать смещение надо изнутри
	// пересборки — при СМЕНЕ РЕЖИМА.
	//
	// Без сброса выход из контейнера оставлял смещение от его состава: список
	// корня короче, и человек видел пустоту, пока не тронет колесо (обкатка
	// заход 3). Обратный вход — та же беда наоборот.
	var sourcesScrollRef *container.Scroll
	// lastDrillID — на состав какого контейнера смотрел прошлый показ; пусто =
	// корень. Сравнение именно с ним, а не с флагом «в контейнере»: переход
	// «папка A → папка B» тоже меняет список целиком.
	lastDrillID := ""
	resetScrollOnModeChange := func(now string) {
		if now == lastDrillID {
			return
		}
		lastDrillID = now
		if sourcesScrollRef != nil {
			sourcesScrollRef.ScrollToOffset(fyne.NewPos(0, 0))
		}
	}
	refreshSourcesList = func() {
		sourcesBox.Objects = sourcesBox.Objects[:0]
		// Событие новых строк (new_rows.go) — до постройки строк: подписчик
		// (подсветка) успевает отметить их, и строки строятся уже отмеченными.
		beginCopyHighlightRows()
		reload := guiState.SourcesReloaded
		guiState.SourcesReloaded = false
		noteSourceRows(presenter.Model(), reload)
		// Ссылка на подсвеченную строку живёт ровно один набор строк:
		// пересборка списка делает прежний виджет мусором, и прокрутка к
		// нему увезла бы список в никуда.
		revealedRow = nil
		// Группа перетаскивания живёт вместе со строками (контракт
		// DragReorderGroup): без сброса запись удалённой строки со старшим
		// индексом оставалась бы навсегда — перетаскивание в конец списка
		// «не срабатывало», а полоса могла разрешиться в чужой индекс.
		dragGroup.Reset()
		m := presenter.Model()
		// SPEC 116 W13 — режим папки: ТОТ ЖЕ список показывает состав одной
		// папки. Ветка стоит до всего остального, потому что в этом режиме
		// строк источников нет вовсе, а не «есть, но других».
		if drill.active() {
			input, ok := renderFolderDrillRows(presenter, guiState, drill, dragGroup, sourcesBox,
				sourcesScrollRef, &folderDrillReorder, refreshSourcesListRef)
			if ok {
				// Подсказка и доступность Add — те же виджеты, у них меняется
				// только текст и состояние: «не меняя интерфейса» значит
				// именно это. Кнопка «Preview all servers…» гаснет — она про
				// ВСЕ источники сразу, и внутри одного контейнера обещала бы
				// не то, что покажет.
				applyFolderDrillChrome(wireguardHelpButton, previewAllBtn,
					guiState.SourceURLEntry, addURLButton, overflowBtn, input.Kind, true)
				// «Где я» — закреплённая шапка секции вместо «Sources»: она
				// не уезжает за прокрутку и она же выход из контейнера.
				sourcesTitleSwap.Objects = []fyne.CanvasObject{
					folderDrillHeader(
						presenter, guiState,
						&m.Sources[input.SourceIndex], input.SourceIndex,
						input.Name, input.Rows, previewRowsBroken(input.Rows),
						drill.announceOpen,
						func() {
							drill.announceOpen = !drill.announceOpen
							refreshSourcesListRef()
						},
						func() {
							drill.leave()
							folderDrillReorder = nil
							refreshSourcesListRef()
						}),
				}
				sourcesTitleSwap.Refresh()
				sourcesBox.Refresh()
				// Смена режима обнуляет прокрутку: смещение от прошлого
				// списка в новом указывает в пустоту.
				resetScrollOnModeChange(drill.folderID)
				scrollCopyHighlightIntoView(sourcesBox, sourcesScrollRef)
				return
			}
			// Контейнера не стало, пока на него смотрели, — молча возвращаемся
			// в корень: показывать состав того, чего нет, не из чего.
			drill.leave()
			folderDrillReorder = nil
		}
		applyFolderDrillChrome(wireguardHelpButton, previewAllBtn,
			guiState.SourceURLEntry, addURLButton, overflowBtn, "", false)
		// Список корня строится ЦЕЛИКОМ, и Total обязан быть нулём: группа
		// перетаскивания общая с режимом контейнера, где на большом составе
		// он выставляется под весь состав (окно строк). Оставшись ненулевым,
		// он разрешил бы бросок источника в слот, которого в корне нет.
		dragGroup.Total = 0
		sourcesTitleSwap.Objects = []fyne.CanvasObject{sourcesLabel}
		sourcesTitleSwap.Refresh()
		resetScrollOnModeChange("")
		if len(m.Sources) == 0 {
			sourcesBox.Add(widget.NewLabel(locale.T("No sources defined in ParserConfig.")))
			// SPEC 191: на пустом списке — WARP одной кнопкой: мастер на
			// вкладке Auto, сценарий стартует сразу.
			getWarp := widget.NewButtonWithIcon(locale.T("Get free WARP servers"), theme.DownloadIcon(), func() {
				wizarddialogs.ShowAddWarpDialog(presenter, nil, applyAddedSources, warpQuickAdd, true)
			})
			sourcesBox.Add(container.NewHBox(getWarp, layout.NewSpacer()))
			sourcesBox.Refresh()
			return
		}

		// Дефолт интервала обновления — настройки приложения (SPEC 118 Т1);
		// читается один раз на перерисовку списка, а не на строку.
		defaultReload := locale.LoadSettings(m.DataDir.Bin()).DefaultSubscriptionReload

		rows := &rootRows{
			presenter: presenter, guiState: guiState, m: m, drill: drill,
			dragGroup: dragGroup, defaultReload: defaultReload, refresh: refreshSourcesList,
		}
		for i := range m.Sources {
			row := rows.build(i)
			if id := m.Sources[i].ID; id != "" && id == revealedSourceID {
				revealedRow = row
			}
			// Регистрируем КАЖДУЮ строку: вычисление точки вставки
			// просматривает полосы всех строк, не только перетаскиваемой.
			dragGroup.Register(i, row)
			sourcesBox.Add(row)
		}

		sourcesBox.Refresh()
		scrollCopyHighlightIntoView(sourcesBox, sourcesScrollRef)
	}

	// Ensure sources list is initialized from current model state
	refreshSourcesList()
	guiState.RefreshSourcesList = refreshSourcesList

	// Строки лежат на фоне блока; полоса прокрутки рисуется поверх содержимого,
	// и место под неё справа держит gutter.
	sourcesScroll := container.NewVScroll(container.NewBorder(nil, nil, nil, components.NewScrollGutter(),
		fynewidget.NewSettingsBlock("", sourcesBox)))
	sourcesScroll.SetMinSize(fyne.NewSize(0, 80))
	// Связываем указатель: до этой строки пересборки уже могли отработать
	// (первый вызов идёт выше), и сброс там просто ничего не делал — на
	// открытии вкладки список и так стоит в начале.
	sourcesScrollRef = sourcesScroll

	// Окно строк на большом контейнере (SPEC 116, раздел «Окно строк на
	// больших контейнерах» в source_folder_drilldown.go): по прокрутке
	// достраиваются подходящие строки, а место остальных держат распорки. Хук
	// сам молчит в режиме корня, на маленьком составе и во время броска —
	// развилку сюда не выносим, она одна и живёт рядом с окном.
	sourcesScroll.OnScrolled = folderDrillScrollHook(
		presenter, guiState, drill, dragGroup, sourcesBox, sourcesScroll)

	// SPEC 115 §3: переход «показать источник» из отчёта «Итога».
	//
	// Список пересобирается целиком (строки — не переиспользуемые ячейки
	// widget.List), поэтому подсветка ставится ДО пересборки, а прокрутка —
	// после: только тогда на руках свежий виджет строки.
	guiState.RevealSource = func(sourceID string) {
		revealedSourceID = strings.TrimSpace(sourceID)
		// Переход из отчёта адресует ИСТОЧНИК, а источники живут в корне:
		// оставшись внутри папки, список показал бы её состав и молча
		// проигнорировал переход.
		drill.leave()
		drill.sel.key = revealedSourceID
		folderDrillReorder = nil
		refreshSourcesList()
		if revealedRow == nil {
			// Источник могли удалить между сборкой и кликом по строке
			// отчёта — законный исход: вкладку показали, прокручивать не к
			// чему.
			return
		}
		sourcesScroll.ScrollToOffset(fyne.NewPos(0, rowOffsetInBox(sourcesBox, revealedRow)))
	}

	// Border, а не HBox: HBox даёт центру только MinSize, а у строки возврата
	// с Truncation он крошечный — имя контейнера схлопывалось в «…».
	sourcesHeader := container.NewBorder(nil, nil, nil, previewAllBtn, sourcesTitleSwap)

	// Sources list fills remaining tab height (preview all servers moved to a
	// separate window).
	//
	// Внешнего ScrollGutter здесь НЕТ: место под полосу держит содержимое
	// прокрутки, второй отступ отодвинул бы список на двойную ширину.
	listBlock := container.NewBorder(
		sourcesHeader,
		nil,
		nil,
		nil,
		sourcesScroll,
	)

	// Поле ввода и список делит ТАСКАЕМЫЙ разделитель, а не приклеенная к
	// верху полоска: в поле вставляют не только ссылку в строку, но и
	// многострочный конфиг wg-quick — в трёх фиксированных строках такой
	// текст не разглядеть и не отредактировать. Ведущего разделителя по
	// прежнему нет: AppTabs уже рисует свой divider под строкой вкладок, и
	// собственная линия первым элементом давала две полоски подряд.
	//
	// Минимальная высота половин — их же MinSize (у поля это те самые 60px
	// от urlEntrySizeRect), поэтому схлопнуть поле в ноль нельзя.
	//
	// Позиция не запоминается между запусками намеренно: это состояние
	// ЭТОГО экрана, как и подсветка источника, — не настройка приложения.
	split := container.NewVSplit(urlContainer, listBlock)
	// Поле ввода занимает свой минимум, всё остальное — списку: он и есть
	// содержимое вкладки, а поле разворачивают под задачу.
	split.SetOffset(0)

	return split
}

// rootRows строит строки источников корня.
type rootRows struct {
	presenter     *wizardpresentation.WizardPresenter
	guiState      *wizardpresentation.GUIState
	m             *wizardmodels.WizardModel
	drill         *folderDrillState
	dragGroup     *fynewidget.DragReorderGroup
	defaultReload string
	refresh       func()
}

// name — как источник зовут в строке и в окнах.
//
// У папки своё имя (Source.Name), у подписки — своё, имя от провайдера или
// хост адреса. У сервера, цепочки и группы — подпись, а без неё тег: под ним
// источник знают правила, и «Source N» вместо него прятал бы единственный
// опознавательный признак.
func (r *rootRows) name(i int) string {
	src := &r.m.Sources[i]
	first := func(names ...string) string {
		for _, n := range names {
			if n = strings.TrimSpace(n); n != "" {
				return n
			}
		}
		return locale.Tf("Source %d", i+1)
	}
	switch src.Kind {
	case corestate.SourceKindFolder:
		return first(src.Name)
	case corestate.SourceKindSubscription:
		return first(wizardbusiness.SourceDisplayName(*src))
	}
	origin, tag, label := "", "", ""
	if src.Origin != nil {
		origin = src.Origin.Raw
	}
	if pool := r.m.NodePoolBySource; i < len(pool) && len(pool[i]) > 0 {
		tag, label = pool[i][0].Tag, pool[i][0].Label
	}
	return first(src.Label, src.Tag, origin, tag, label)
}

// warnings — предупреждения источника: куски строки и полные тексты для
// подсказки. Они живут, пока живёт причина: реестр сборки переписывается
// каждой сборкой, до первой сборки и после правки он пуст и молчит.
func (r *rootRows) warnings(i int, name string, open func()) (parts []fynewidget.RowPart, texts []string) {
	src := &r.m.Sources[i]
	add := func(text string, color fyne.ThemeColorName, full string, tapped func()) {
		if tapped == nil {
			tapped = func() { dialogs.ShowInfo(r.guiState.Window, name, full) }
		}
		parts = append(parts, fynewidget.RowPart{Text: text, Color: color, ToolTip: full, Tapped: tapped})
		texts = append(texts, full)
	}

	chainRefused := false
	if src.Kind == corestate.SourceKindChain {
		if supported, _ := config.ChainSupportedByCore(); !supported {
			chainRefused = true // отсюда же и «не дал серверов»
			add(locale.T("this core cannot build chains"), theme.ColorNameError,
				locale.T("[chain] core has no chain support"), open)
		}
	}
	dropped, droppedReason := config.DroppedNodesForSource(src.ID)
	// Пустая папка — не сбой: её создали и ещё не наполнили.
	parseFailed := config.ParseFailedSourceReason(src.ID)
	if chainRefused || (src.Kind == corestate.SourceKindFolder && len(src.Nodes) == 0) {
		parseFailed = ""
	}
	// Одно из трёх: источник вне конфига серверов не даёт, а не давший ни
	// одного ничего и не терял.
	if reason := config.ExcludedSourceReason(src.ID); reason != "" {
		add(locale.T("not in the config"), theme.ColorNameWarning, locale.Tf("Excluded from the config: %s", reason), nil)
	} else if parseFailed != "" {
		add(locale.T("gave no servers"), theme.ColorNameWarning, locale.Tf("No nodes from this source: %s", parseFailed), nil)
	} else if dropped > 0 {
		add(locale.Tf("left out: %d", dropped), theme.ColorNameWarning, locale.Tf("%d node(s) dropped: %s", dropped, droppedReason), nil)
	}
	if meta := diagOf(src); src.Kind == corestate.SourceKindSubscription && meta.lastStatus() == "err" {
		text := locale.T("update failed")
		if n := meta.errorCount(); n > 1 {
			text = locale.Tf("update failed ×%d", n)
		}
		add(text, theme.ColorNameWarning, locale.T("Subscription update failed — click for details"), r.fetchDetails(i, name))
	}
	// Источник работает частично: выпал член группы, не нашлась позиция
	// цепочки. Причины уже переведены сборкой.
	if emitted := config.EmitWarningsForSource(src.ID); len(emitted) > 0 {
		add(locale.Tf("config build: %s", warningsText(len(emitted))), theme.ColorNameWarning, strings.Join(emitted, "\n"), nil)
	}
	// Содержимое серверов: по строкам видно в папке, у сервера — в его окне.
	if n := sourceWarnedNodes(src); n > 0 {
		add(warningsText(n), theme.ColorNameWarning, locale.Tf("%d node(s) with warnings", n), open)
	}
	return parts, texts
}

// fetchDetails открывает окно последнего обновления подписки: ошибка или
// сообщение провайдера. Диагностика копируется: окно рисуется вне владельца
// модели.
func (r *rootRows) fetchDetails(i int, name string) func() {
	src := &r.m.Sources[i]
	diag := &wizarddialogs.SourceDiag{}
	if src.Meta != nil {
		diag.Meta = *src.Meta
	}
	if src.UpdateStatus != nil {
		diag.Status = *src.UpdateStatus
	}
	return func() { wizarddialogs.ShowSourceErrorDialog(r.guiState.Window, name, diag) }
}

// tooltip — заполненные поля источника. Пустых «URL:» под курсором не бывает.
func (r *rootRows) tooltip(src *corestate.Source, facts, warnings []string) string {
	var lines []string
	add := func(key, val string) {
		if strings.TrimSpace(val) != "" {
			lines = append(lines, fmt.Sprintf("%s: %s", key, val))
		}
	}
	add("URL", src.URL)
	if src.TagPolicy != nil {
		add("tag_prefix", src.TagPolicy.Prefix)
		add("tag_postfix", src.TagPolicy.Postfix)
	}
	if src.Replace != nil && strings.TrimSpace(src.Replace.Tag) != "" {
		lines = append(lines, fmt.Sprintf("replace: %s (%s)", src.Replace.Tag, src.Replace.Mode))
	}
	for _, f := range facts {
		if f != "" {
			lines = append(lines, f)
		}
	}
	if tip := metaTooltip(diagOf(src)); tip != "" {
		lines = append(lines, "—— meta ——", tip)
	}
	return strings.Join(append(lines, warnings...), "\n")
}

// build — строка источника i.
func (r *rootRows) build(i int) fyne.CanvasObject {
	src := &r.m.Sources[i]
	id, name, meta := src.ID, r.name(i), diagOf(src)
	isSub := src.Kind == corestate.SourceKindSubscription
	isFolder := src.Kind == corestate.SourceKindFolder

	edit := func() {
		r.presenter.MergeGUIToModel()
		m := r.presenter.Model()
		if m == nil || i >= len(m.Sources) {
			return
		}
		showSourceEditWindow(r.presenter, r.guiState, r.guiState.Window, i, name)
	}
	// Клик по контейнеру проваливается в состав, по узлу — открывает его окно.
	open := edit
	if isSub || isFolder {
		open = func() {
			if strings.TrimSpace(id) == "" {
				return
			}
			r.drill.enter(id)
			r.refresh()
		}
	}

	spec := sourceRowSpec{
		Key: id, Name: name, On: src.Enabled, OnOpen: open,
		Drag: r.dragGroup, Index: i, CopyKey: rowKey{id: id},
	}
	parts, warnings := r.warnings(i, name, open)

	// Факты: состав, сведения подписки, описание сервера или группы.
	var facts []string
	switch src.Kind {
	case corestate.SourceKindFolder:
		spec.Icon, spec.IconTip = icons.Folder, locale.T("folder")
	case corestate.SourceKindSubscription:
		spec.Icon, spec.IconTip = icons.Download, locale.T("subscription")
	case corestate.SourceKindChain:
		spec.Icon, spec.IconTip = icons.Nodes, locale.T("Chain")
		facts = append(facts, locale.Tf("servers in the chain: %d", len(src.Hops)))
	}
	if isSub || isFolder {
		// Кэш счёта считается при переходе на вкладку, а Sources открыта
		// первой: пока его нет, счёт берётся из самой записи.
		on, total := nodesOn(src), len(src.Nodes)
		if c, ok := r.m.SourceNodeCounts[i]; ok {
			on, total = c.Enabled, c.Total
		}
		if total > 0 || isFolder {
			facts = append(facts, serversText(on, total))
		}
	}
	if isSub {
		facts = append(facts, subscriptionFacts(meta, src.Update, r.defaultReload)...)
	}
	description := sourceRowSubtitle(src, r.m.Sources)
	if icon, text := icons.SplitMark(description); icon != nil {
		spec.Icon, spec.IconTip, description = icon, icons.MarkTip(description), text
	} else if src.Kind == corestate.SourceKindAuto {
		spec.Icon = icons.Auto
	}
	facts = append(facts, spacedDots(description))
	// Тёзке сборка даёт «Имя #2»: строка показывает имя записи, а рядом — под
	// каким именем сервер стоит в конфиге.
	if inConfig := wizardbusiness.RootServerConfigTag(r.m, i); inConfig != "" {
		facts = append(facts, locale.Tf("in config: %s", inConfig))
	}

	var menu []*fyne.MenuItem
	if hint := proxyHintPart(src, func() { showAddAsProxyDialog(r.presenter, r.guiState, id) }); hint.Text != "" {
		parts = append(parts, hint)
		menu = append(menu, fyne.NewMenuItem(hint.Text, hint.Tapped))
	}
	if isSub && meta != nil {
		notice := meta.providerAnnounce() != nil && !meta.providerAnnounce().IsEmpty()
		if notice && meta.lastStatus() != "err" {
			parts = append(parts, fynewidget.RowPart{
				Text: locale.T("Provider message"), Color: theme.ColorNameHyperlink,
				Tapped: r.fetchDetails(i, name), ToolTip: locale.T("Provider sent a notice — click to read"),
			})
			menu = append(menu, fyne.NewMenuItem(locale.T("Provider message"), r.fetchDetails(i, name)))
		} else if meta.lastStatus() == "err" {
			menu = append(menu, fyne.NewMenuItem(locale.T("Update error"), r.fetchDetails(i, name)))
		}
	}
	for _, f := range facts {
		parts = append(parts, fynewidget.RowPart{Text: f})
	}
	spec.Details = parts
	spec.ToolTip = r.tooltip(src, facts, warnings)

	spec.OnSwitch = func(enabled bool) bool {
		m := r.presenter.Model()
		if i >= len(m.Sources) {
			return false
		}
		if enabled {
			refusal := wizardbusiness.SwitchOnRefusal(m, func(after *wizardmodels.WizardModel) {
				after.Sources[i].Enabled = true
			})
			if refusal != "" {
				dialog.ShowError(errors.New(refusal), r.guiState.Window)
				return false
			}
		}
		foldNotice := wizardbusiness.WatchFolds(m)
		// Через единый сеттер узла: включение рукой стирает вердикт ядра
		// (SPEC 132, PARSING_PRINCIPLES §9.4).
		m.Sources[i].Node.SetNodeEnabled(enabled)
		r.presenter.SourcesChanged(wizardpresentation.SourcesChange{})
		if enabled {
			showFoldNotice(r.guiState.Window, foldNotice(m))
		}
		return true
	}

	action := func(icon fyne.Resource, tip string, do func()) {
		spec.Actions = append(spec.Actions, sourceRowAction{Icon: icon, Tip: tip, Do: do})
	}
	if icon, link, openLink, ok := supportLink(meta); ok {
		action(icon, link, openLink)
		menu = append(menu, fyne.NewMenuItem(locale.T("Support page"), openLink))
	}
	if isSub && id != "" {
		fetch := func() { refreshOneSourceFromUI(r.presenter, r.guiState, id) }
		action(icons.Refresh, locale.T("Fetch this subscription now"), fetch)
		menu = append(menu, fyne.NewMenuItem(locale.T("Fetch now"), fetch))
	}
	// Окно узла открывает клик по строке, контейнеру нужна своя кнопка.
	if isSub || isFolder {
		action(icons.Edit, locale.T("Edit"), edit)
	}
	inFolder := 0
	if isFolder {
		inFolder = len(src.Nodes)
	}
	action(icons.Delete, locale.T("Del"), func() {
		showSourceRowDeleteDialog(r.presenter, r.guiState, i, id, name, inFolder)
	})

	if isSub || isFolder {
		spec.OnMenu = func(pe *fyne.PointEvent) {
			showSourceContainerContextMenu(r.presenter, r.guiState, i, name, pe, open, menu...)
		}
	} else {
		// У корня тег-политики нет: сырой тег равен финальному.
		kind, rawTag := src.Kind, src.NodeTagOrLabel()
		spec.OnMenu = func(pe *fyne.PointEvent) {
			showSourceRowNodeContextMenu(r.presenter, r.guiState, i, kind, rawTag, name, pe)
		}
	}
	return newSourceRow(spec, &r.drill.sel)
}

// rowOffsetInBox — вертикальное смещение строки внутри вертикального
// контейнера, посчитанное по МИНИМАЛЬНЫМ размерам предыдущих строк, а не по
// Position().Y самой строки.
//
// Position().Y здесь не годится: список пересобирается целиком, и прокрутка
// зовётся сразу за пересборкой — layout к этому моменту ещё не отработал, у
// свежесозданных виджетов Position нулевая, и «прокрутка к источнику»
// молча уезжала в начало списка. Ждать layout'а вторым fyne.Do — гонка с
// неизвестным числом кадров: разложиться контейнер может и позже.
//
// VBox выкладывает детей подряд с одним отступом между ними и берёт высоту
// каждого из MinSize — те же слагаемые, что суммируются здесь. MinSize
// считается по требованию, до всякого layout'а, поэтому ответ верен уже в
// момент пересборки. Невидимые дети пропускаются: VBox им места не отводит.
func rowOffsetInBox(box *fyne.Container, row fyne.CanvasObject) float32 {
	if box == nil || row == nil {
		return 0
	}
	pad := theme.Padding()
	var y float32
	for _, o := range box.Objects {
		if o == row {
			return y
		}
		if o == nil || !o.Visible() {
			continue
		}
		y += o.MinSize().Height + pad
	}
	// Строки нет в контейнере — прокручивать не к чему; ноль честнее
	// произвольной точки.
	return 0
}
