package ui

import (
	"errors"
	"image/color"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	ttwidget "github.com/dweymouth/fyne-tooltip/widget"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/config"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/textnorm"
	"singbox-launcher/ui/components"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	tooltipExportUrisText         = "Copy share links for all rows visible now, in current list order (one URI per line; hidden ping-error rows are skipped; excludes selector, urltest, direct)."
	tooltipExportUrisSelectedText = "Copy share links for selected proxies only (multiple selection), in current list order (same URI rules as the default copy)."
)

// ProxyListPanel — построенная панель списка прокси вместе с её СОБСТВЕННЫМИ
// виджетами и колбэками (SPEC 098).
//
// Local и Remote держат по независимому экземпляру: у каждого свой список
// узлов, своя выбранная группа и свои строки статуса. Раньше оба писали в
// общие слоты `UIService`, и второй конструктор затирал первый — обновления с
// Remote прилетали в виджеты Local, а переключение вкладки перетирало
// состояние соседней.
//
// Слоты `UIService` (ProxiesListWidget, ApiStatusLabel, ListStatusLabel,
// RefreshAPIFunc, ResetAPIStateFunc, AutoPingAfterConnectFunc) рассчитаны на
// одного владельца: их дёргают снаружи — main.go, core, горячие клавиши, —
// и адресовать они должны АКТИВНУЮ панель. Поэтому привязка делается не в
// конструкторе, а в Activate() при переключении вкладки.
type ProxyListPanel struct {
	// reloadGroups перечитывает список selector-групп у активного ядра.
	reloadGroups func()
	// Content — корневой контейнер панели (левая колонка вкладки).
	Content fyne.CanvasObject

	// scope — чьё состояние ведёт эта панель. Обе строятся на старте, когда
	// активна ScopeLocal, поэтому «активную» область спрашивать нельзя:
	// панель обязана знать свою.
	scope services.ProxyScope

	// Собственные виджеты и колбэки панели; переезжают в UIService на Activate.
	apiStatusLabel       *widget.Label
	listStatusLabel      *widget.Label
	proxiesList          *widget.List
	refreshAPI           func()
	resetAPIState        func()
	autoPingAfterConnect func()
	setEnabled           func(bool)
	clear                func()

	// syncFilterGroup — смена Selector group: снимок фильтра прежней группы
	// запоминается, у новой восстанавливается свой (память пер-группа,
	// см. servers_filter.go).
	syncFilterGroup func(group string)

	// autoRefresh — тикер тихого перечитывания списка (только Remote,
	// см. proxy_list_panel_autorefresh.go). nil на Local.
	autoRefresh *proxyAutoRefresh
	// silentRefresh — обновление без побочных эффектов ручного действия
	// (скролл, статус-строка). Дёргается тикером.
	silentRefresh func(*core.AppController)

	// endpointPoll / endpointStates — опрос и кеш состояний WG/AWG-узлов
	// (servers_node_info_wireguard.go). Кеш трогается только в UI-потоке.
	endpointPoll   *proxyAutoRefresh
	endpointStates map[string]services.EndpointStatus
}

// AutoRefresh возвращает тикер авто-обновления панели (nil на Local).
func (p *ProxyListPanel) AutoRefresh() *proxyAutoRefresh {
	if p == nil {
		return nil
	}
	return p.autoRefresh
}

// SetEnabled показывает или прячет содержимое панели.
//
// Нужен вкладке Remote: до Connect у неё нет собеседника, и вся панель —
// дропдаун групп, сортировка, ping — вела бы в пустоту. Показывать
// неработающие органы управления хуже, чем не показывать их вовсе.
func (p *ProxyListPanel) SetEnabled(on bool) {
	if p != nil && p.setEnabled != nil {
		p.setEnabled(on)
	}
}

// Activate делает панель владельцем разделяемых слотов UIService.
//
// Вызывается при выборе её вкладки: внешние потребители (авто-пинг после
// resume, ResetAPIState из core, Cmd+P) обязаны попадать в тот список,
// который пользователь сейчас видит.
func (p *ProxyListPanel) Activate(ac *core.AppController) {
	if p == nil || ac == nil || ac.UIService == nil {
		return
	}
	ac.UIService.ApiStatusLabel = p.apiStatusLabel
	ac.UIService.ListStatusLabel = p.listStatusLabel
	ac.UIService.ProxiesListWidget = p.proxiesList
	ac.UIService.RefreshAPIFunc = p.refreshAPI
	// ResetAPIStateFunc — исключение: его зовут только события ЛОКАЛЬНОГО ядра
	// (старт, стоп, UpdateUI при «ядро не запущено», смена движка), поэтому
	// слот всегда у Local. Отданный Remote, он чистил список подключённой
	// машины всякий раз, когда своё ядро стояло.
	if p.scope == services.ScopeLocal {
		ac.UIService.ResetAPIStateFunc = p.resetAPIState
	}
	ac.UIService.AutoPingAfterConnectFunc = p.autoPingAfterConnect
}

// Refresh перезагружает список панели, если она активна.
func (p *ProxyListPanel) Refresh() {
	if p != nil && p.refreshAPI != nil {
		p.refreshAPI()
	}
}

// Clear очищает список панели, НЕ ходя в сеть.
//
// Нужен при отключении от машины: собеседника уже нет, и Refresh ушёл бы
// за узлами с пустой группой, отвечая ошибкой на штатное действие.
func (p *ProxyListPanel) Clear() {
	if p != nil && p.clear != nil {
		p.clear()
	}
}

// ResetState сбрасывает список панели и перечитывает её группы — то же, что
// UIService.ResetAPIStateFunc, но адресно: слот принадлежит вкладке на экране,
// а звать сброс нужно и панели, которая сейчас скрыта.
func (p *ProxyListPanel) ResetState() {
	if p != nil && p.resetAPIState != nil {
		p.resetAPIState()
	}
}

// SetListStatus пишет в строку состояния под списком ЭТОЙ панели.
func (p *ProxyListPanel) SetListStatus(text string) {
	if p != nil && p.listStatusLabel != nil {
		p.listStatusLabel.SetText(text)
	}
}

// CreateProxyListPanel строит панель списка прокси — левую колонку обеих
// вкладок (SPEC 098 §2.1).
//
// Один и тот же КОД на Local и Remote (поведение, сортировка, ping и
// переключение узла обязаны совпадать), но РАЗНЫЕ экземпляры: у каждой
// вкладки своё состояние. Чьи прокси показывать, решает активный транспорт
// (см. lxd_remote_override).
//
// Шапки управления машиной здесь нет: питанием локального ядра управляет
// правая колонка Local, удалённым — строка машины на Remote.
func CreateProxyListPanel(ac *core.AppController, scope services.ProxyScope) *ProxyListPanel {
	panel := &ProxyListPanel{scope: scope}
	apiStatusLabel := widget.NewLabel(locale.T("Status: Not checked"))
	panel.apiStatusLabel = apiStatusLabel
	status := widget.NewLabel(locale.T("Click 'Load Proxies'"))
	panel.listStatusLabel = status
	errorLine := newErrorStatusLine(ac)

	var (
		selectorOptions []string
		defaultSelector string
	)
	// Локальный config.json описывает ТОЛЬКО локальное ядро, поэтому группы из
	// него читает лишь local-панель.
	//
	// Для remote-панели он не источник ни при каких условиях: до Connect у неё
	// вообще нет собеседника, а группы у машины свои. Без этого различия
	// дропдаун на Remote при старте заполнялся группами своего ядра
	// (`vpn ①`, `ru VPN`…) — чужой список под именем удалённой машины.
	if scope == services.ScopeLocal {
		var err error
		selectorOptions, defaultSelector, err = config.GetSelectorGroupsFromConfig(ac.FileService.ConfigPath)
		// Сваливаемся на "proxy-out" дефолт ниже; различие «файла ещё нет» и
		// «файл битый» разбирает logSelectorConfigErr.
		logSelectorConfigErr(err)
	}
	// SPEC 097: при подключении к удалённому демону локальный config.json не
	// описывает ЕГО ядро — группы спрашиваем у самого демона по gRPC.
	//
	// SPEC 113-E (M5): только для remote-панели. Спросив глобальный
	// RemoteDaemonGroups() без гейта по scope, Local-панель получала группы
	// РОУТЕРА при подключённой машине — тот же класс, что «remote-override
	// глобальный».
	if scope == services.ScopeRemote {
		if remoteGroups, isRemote, groupsErr := RemoteDaemonGroups(); isRemote {
			// Выбрана удалённая машина: её группы — единственный корректный
			// источник. При ошибке НЕ откатываемся на локальный config.json —
			// он описывает другое ядро, и подстановка выдавала бы чужой список
			// за список выбранной машины.
			selectorOptions = remoteGroups
			defaultSelector = ""
			if len(remoteGroups) > 0 {
				defaultSelector = remoteGroups[0]
			} else if groupsErr != nil {
				debuglog.WarnLog("proxy_list_panel: remote groups unavailable: %v", groupsErr)
			}
		}
	}
	// Заглушка "proxy-out" — только для local: у него ядро есть всегда, и
	// пустой дропдаун был бы тупиком. На Remote до Connect список честно пуст.
	if len(selectorOptions) == 0 && scope == services.ScopeLocal {
		selectorOptions = []string{"proxy-out"}
	}
	// Порядок — Направления, затем папки, как в их списках (12.12).
	if ordered := orderSelectorSnapshot(selectorGroupsSnapshot{options: selectorOptions, defaultGroup: defaultSelector}, effectiveNodeStatePath(ac, scope)); scope == services.ScopeRemote {
		selectorOptions, defaultSelector = ordered.options, ordered.defaultGroup
	} else {
		selectorOptions = ordered.options
	}
	selectedGroup := defaultSelector
	// loadedGroup — группа, чей список сейчас на экране (только UI-поток).
	// Цифры уходящей группы запоминаются по паре (группа, узел), SPEC 202.
	loadedGroup := ""
	// requestedGroup — группа последнего запроса списка (только UI-поток).
	requestedGroup := ""
	lastPingErr := func(name string) string {
		if ac.APIService == nil {
			return ""
		}
		return ac.APIService.LastPingErrorIn(scope, name)
	}
	if selectedGroup == "" && len(selectorOptions) > 0 {
		selectedGroup = selectorOptions[0]
	}
	// Only set SelectedClashGroup if it's not already set (to preserve value from initialization)
	//
	// SPEC 098: пишем в СВОЮ область, а не в активную. Обе панели строятся на
	// старте, когда активна ScopeLocal, поэтому remote-панель записывала свою
	// группу в local-состояние, а её собственное оставалось пустым — и первый
	// же запрос к машине уходил с group="" («Daemon: group "" not found»),
	// хотя дропдаун показывал proxy-out.
	if ac.APIService != nil {
		currentGroup := ac.APIService.SelectedClashGroupIn(panel.scope)
		if currentGroup == "" {
			ac.APIService.SetSelectedClashGroupIn(panel.scope, selectedGroup)
		} else {
			// Use existing value, but update selectedGroup variable for UI
			selectedGroup = currentGroup
		}
	}

	var (
		groupSelect                      *widget.Select
		suppressSelectCallback           bool
		applySavedSort                   func()                      // Объявляем переменную заранее, значение будет присвоено позже
		pingAllGeneration                uint64                      // инкремент при новом «ping all» — устаревшие воркеры не трогают UI
		selectedProxyNames               = make(map[string]struct{}) // выделение по тегу (устойчиво к фильтру/сортировке)
		selectionAnchorVis               = -1                        // якорь для Shift+клик (индекс в текущем отображаемом списке)
		reconcileListSelection           func()
		applyServersPointerSelection     func(rowID int, proxyName string, tapMods fyne.KeyModifier)
		refreshServersProxySelectionUI   func()
		exportShareURIsButton            *ttwidget.Button
		syncExportShareURIsButtonTooltip func()

		// --- Фильтр списка (servers_filter.go / servers_filter_window.go) ---
		//
		// В ПАМЯТИ панели, на диск не пишется: отбор — рабочее состояние
		// сеанса, а не настройка (так же в LxBox §048 #5).
		//
		// serversFilter — фильтр ТЕКУЩЕЙ группы; снимки остальных лежат в
		// serversFilterByGroup (память пер-группа, LxBox §083). Один общий
		// фильтр означал бы, что регулярка, набранная под пул одной страны,
		// молча прячет весь список соседнего Направления.
		serversFilter        = newServersFilterState()
		serversFilterByGroup = map[string]serversFilterState{}
		serversFilterGroup   = selectedGroup
		// serversFilterRev — ревизия фильтра; растёт на каждую правку и входит
		// в ключ кэша видимого среза.
		serversFilterRev uint64
		// serversFacets — сводка по текущему списку (протоколы, транспорты,
		// источники, эмодзи). Обновляется вместе со срезом, а не на строку:
		// внутри неё разбор config.json и state.json.
		serversFacets serversFilterFacets

		serversViewCache      []api.ProxyInfo
		serversViewCacheState serversViewCacheKey
		serversViewCacheValid bool

		serversFilterButton          *ttwidget.Button
		serversFilterBadge           *fynewidget.BadgeDot
		serversFilterWin             *serversFilterWindow
		applyServersFilterUI         func()
		syncServersFilterButton      func()
		refreshServersFacets         func()
		updatePingErrorsFilterButton func()

		// --- Псевдо-направление NETWORKS (SPEC 148, LxBox §579) ---
		//
		// Только вид: selectedGroup и выбор группы в APIService при NETWORKS
		// не меняются, поэтому выход трафика, трей и Debug API его не видят.
		// networksTags — узлы NETWORKS по собранному конфигу (пусто — пункта
		// нет); networksOption — строка пункта в дропдауне (networksOptionLabel).
		networksTags      []string
		networksOpen      bool
		networksOption    string
		setGroupOptions   func([]string)
		applyNetworksMode func()
	)

	// --- Логика обновления и сброса ---

	// grpcPath — панель говорит с ядром по gRPC: свой демон или подключённая
	// машина lxd. У remote-конфига Clash API нет, хотя локальный бэкенд при
	// этом может оставаться classic.
	grpcPath := func() bool {
		_, _, lxdConnected := GetLxdRemoteOverride()
		return ac.BackendMode() == core.BackendDaemon || (scope == services.ScopeRemote && lxdConnected)
	}

	// reportGRPCError раскладывает ошибку gRPC-пути по строке состояния,
	// строке под списком и журналу Diagnostics → Errors. Общий для проверки
	// связи и загрузки списка.
	//
	// Диалога нет нигде: запрос к машине живёт до 25 секунд и возвращается,
	// когда пользователь уже на другой вкладке, — окно с сырым «rpc error:
	// code = DeadlineExceeded» вставало поверх чужого экрана и ничего ему не
	// объясняло.
	//
	// lanHint считается заранее и вне UI-потока (внутри контрольный dial).
	reportGRPCError := func(err error, lanHint string) {
		// FailedPrecondition = канал и сопряжение живы, но ядро внутри демона
		// не запущено. Это штатное состояние, а не сбой. Состояние связи с
		// демоном показывает кружок у «Core Status», а строка говорит, что
		// канал в порядке, стоит ядро.
		//
		// Проверка стоит ДО «❌ gRPC unavailable»: иначе крестик успевал
		// мигнуть перед правильным текстом.
		if strings.Contains(err.Error(), "service is not started") {
			errorLine.Hide()
			panel.apiStatusLabel.SetText(locale.T("✅ gRPC (daemon) · core stopped"))
			if panel.listStatusLabel != nil {
				panel.listStatusLabel.SetText(locale.T("The core is stopped — press Start to load the node list."))
			}
			return
		}
		// Группа машины ещё не прочитана — это не сбой, а момент до первого
		// чтения списка; хватает строки состояния.
		if services.IsRemoteGroupUnknown(err) {
			if panel.listStatusLabel != nil {
				panel.listStatusLabel.SetText(locale.T("Reading the machine's selector groups…"))
			}
			return
		}
		panel.apiStatusLabel.SetText(locale.T("❌ gRPC unavailable"))
		// Машина недоступна по сети (роутер перезагружается, сменился Wi-Fi,
		// кабель): показывать сырой «rpc error: code = Unavailable desc =
		// transport: Error while dialing…» — значит пугать текстом, из
		// которого пользователю нечего извлечь.
		if isUnreachableErr(err) {
			// Мгновенный EHOSTUNREACH к LAN-адресу — не про «включена ли
			// машина»: это блокировка macOS «Локальная сеть» (NECP при
			// сломанной подписи бандла). Общий текст здесь вредит —
			// отправляет проверять не то.
			msg := lanHint
			if msg == "" {
				msg = locale.T("The machine is not answering. Check that it is powered on and reachable on the network, then press Connect again.")
			}
			RecordBackgroundError(errorTopicDaemon, locale.T("Daemon"), errors.New(msg))
			errorLine.Show(errorTopicDaemon)
			if panel.listStatusLabel != nil {
				// Текст про машину и Connect — только списку машины: у своего
				// демона нет ни того, ни другого.
				if scope == services.ScopeRemote {
					panel.listStatusLabel.SetText(msg)
				} else {
					panel.listStatusLabel.SetText(locale.Tf("Error: %s", err.Error()))
				}
			}
			return
		}
		RecordBackgroundError(errorTopicDaemon, "gRPC", err) // l10n-exempt: protocol name
		errorLine.Show(errorTopicDaemon)
		if panel.listStatusLabel != nil {
			panel.listStatusLabel.SetText(locale.Tf("Error: %s", err.Error()))
		}
	}

	// adoptGroupList переносит в свежий ответ группы запомненные цифры и
	// отмечает её показанной. Только UI-поток.
	adoptGroupList := func(group string, proxies []api.ProxyInfo) {
		// Preserve local ping state (Delay / Error) when refreshing from API so switching tabs does not reset button text.
		// По карте имён, а не вложенным циклом (SPEC 197): на 5 тыс.
		// узлов это 25 млн сравнений на главном потоке. Первое
		// вхождение имени — как у прежнего обхода с break.
		//
		// SPEC 202: цифры берутся только у той же группы. У каждого
		// Направления свой URL проверки, и у одного узла в разных
		// группах разные цифры — смешивать их нельзя. Уходящая
		// группа запоминается, вернувшейся отдаются её последние.
		oldProxies := ac.APIService.ProxiesViewIn(scope)
		sameGroup := loadedGroup == group && !networksOpen
		if !sameGroup && loadedGroup != "" && !networksOpen {
			rememberGroupDelays(scope, loadedGroup, oldProxies, lastPingErr)
		}
		oldByName := make(map[string]int, len(oldProxies))
		if sameGroup {
			for j := range oldProxies {
				if _, seen := oldByName[oldProxies[j].Name]; !seen {
					oldByName[oldProxies[j].Name] = j
				}
			}
		}
		for i := range proxies {
			if j, ok := oldByName[proxies[i].Name]; ok {
				keepOwnDelay(&proxies[i], oldProxies[j])
				continue
			}
			if rec, ok := recallGroupDelay(scope, group, proxies[i].Name); ok {
				keepOwnDelay(&proxies[i], rec.asProxy())
				if proxies[i].Delay == -1 && !proxies[i].DelayFromCore && ac.APIService != nil {
					ac.APIService.SetLastPingErrorIn(scope, proxies[i].Name, rec.Err)
				}
			}
		}
		loadedGroup = group
	}

	// showGroupList ставит на экран список группы вместе с обвязкой: цифры,
	// чипы фильтра, сортировка, строка статуса, трей. Общий для обычной
	// загрузки и тихого обновления, сменившего группу. Только UI-поток.
	showGroupList := func(group string, proxies []api.ProxyInfo, now string) {
		// Список пришёл — связь есть, прежняя ошибка неактуальна.
		errorLine.Hide()

		adoptGroupList(group, proxies)
		// Keep "direct-out" and active proxy at the top regardless of sort.
		ac.APIService.SetProxiesListIn(scope, reorderWithPinned(ac, scope, proxies))
		ac.APIService.SetActiveProxyNameIn(scope, now)

		// Сводка фильтра — по СВЕЖЕМУ составу: чипы перечисляют то,
		// что реально есть в списке, и на прежнем составе предлагали
		// бы протоколы и источники исчезнувших узлов.
		if refreshServersFacets != nil {
			refreshServersFacets()
			applyServersFilterUI()
			if serversFilterWin != nil {
				serversFilterWin.rebuildChips()
				serversFilterWin.refreshTitle()
			}
		}

		// Применяем сохраненную сортировку после загрузки
		if applySavedSort != nil {
			applySavedSort()
		}

		// Примечание: автоматическое переключение на сохраненный прокси выполняется
		// только в AutoLoadProxies при старте sing-box, здесь только обновляем список

		if panel.proxiesList != nil {
			panel.proxiesList.Refresh()
			panel.proxiesList.ScrollToTop()
		}
		if reconcileListSelection != nil {
			reconcileListSelection()
		}

		if panel.listStatusLabel != nil {
			panel.listStatusLabel.SetText(locale.Tf("Proxies loaded for '%s'. Active: %s", group, textnorm.NormalizeProxyDisplay(now)))
		}

		// Update tray menu with new proxy list
		if ac.UIService != nil && ac.UIService.UpdateTrayMenuFunc != nil {
			ac.UIService.UpdateTrayMenuFunc()
		}
	}

	var onLoadAndRefreshProxies func()
	onLoadAndRefreshProxies = func() {
		if ac.APIService == nil {
			dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API service is not initialized")) // l10n-exempt: product name
			return
		}
		_, _, clashAPIEnabled, _ := EffectiveClashAPIConfigIn(ac, scope)
		if !clashAPIEnabled {
			dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API is disabled: config error")) // l10n-exempt: product name
			if panel.listStatusLabel != nil {
				panel.listStatusLabel.SetText(locale.T("Clash API disabled due to config error"))
			}
			return
		}

		group := selectedGroup
		if group == "" {
			return
		}
		requestedGroup = group
		if panel.listStatusLabel != nil {
			panel.listStatusLabel.SetText(locale.Tf("Loading proxies for '%s'...", group))
		}
		go func(group string) {
			if platform.IsSleeping() {
				return
			}
			// SPEC 064: capture generation для drop-stale если override
			// сменился пока запрос летит.
			gen := CurrentGeneration()
			transport := EffectiveProxyTransportIn(ac, scope)
			proxies, now, err := transport.GroupProxies(group)
			// Диагноз «no route to host» ходит в сеть — считаем до fyne.Do.
			viaGRPC := grpcPath()
			lanHint := ""
			if err != nil && viaGRPC {
				lanHint = lanDenialHint(diagnoseLanDenialFromErr(err))
			}
			fyne.Do(func() {
				if gen != CurrentGeneration() {
					// Endpoint override сменился — результат stale, drop без write в UI.
					return
				}
				if group != selectedGroup {
					// Пока ответ шёл, выбрали другую группу: её узлы под
					// новым именем показывать нельзя.
					debuglog.DebugLog("proxy_list_panel: late answer for group %q dropped, selected %q", group, selectedGroup)
					// Группу могло сменить перечитывание списка групп — оно
					// загрузку не запускает, и этот ответ был единственным.
					if requestedGroup == group {
						if _, _, enabled, _ := EffectiveClashAPIConfigIn(ac, scope); enabled {
							onLoadAndRefreshProxies()
						}
					}
					return
				}
				if err != nil {
					// Без диалога: загрузку зовут и фоновые пути (смена
					// группы при перечитывании, возврат связи), а ответ
					// недоступной машины приходит через 25 секунд — поверх
					// вкладки, на которой пользователь уже занят другим.
					// Ошибка — в строке под списком и в журнале.
					if viaGRPC {
						reportGRPCError(err, lanHint)
						return
					}
					RecordBackgroundError(errorTopicClashAPI, "Clash API", err) // l10n-exempt: product name
					errorLine.Show(errorTopicClashAPI)
					if panel.listStatusLabel != nil {
						panel.listStatusLabel.SetText(locale.Tf("Error: %s", err.Error()))
					}
					return
				}
				showGroupList(group, proxies, now)
			})
		}(group)
	}

	// Функция для обновления списка селекторов (вызывается когда sing-box
	// запущен и конфиг загружен, а также при смене источника).
	//
	// SPEC 097: источник групп зависит от ВЫБРАННОЙ машины. Для удалённой
	// локальный config.json описывает не её ядро — спрашиваем группы у
	// самого демона по gRPC. Без этого список групп оставался от локального
	// ядра, хотя прокси внутри уже приезжали с роутера.
	//
	// SPEC 113-E (M4): сбор данных — ВСЕГДА в фоне. Четыре из пяти путей
	// вызова приходят с UI-потока (UpdateUI → ResetAPIStateFunc, колбэки
	// успешного теста связи, клики по ↻ и по пульсу), а сбор ходит на диск и
	// по gRPC к машине. Недоступный роутер держал главный цикл на весь
	// dial-дедлайн — отсюда «зависший Stop». Виджеты трогаем строго через
	// fyne.Do: прямые SetOptions/SetSelected из горутины бэкенда ломали
	// очередь UI-вызовов, и статус-панель Local застревала на «Stopping…».
	reloader := &selectorReloader{}
	reloader.collect = func() selectorGroupsSnapshot {
		snap := collectSelectorGroups(scope, ac.FileService.ConfigPath)
		logSelectorConfigErr(snap.err)
		// Порядок — Направления, затем папки, как в их списках (12.12).
		return orderSelectorSnapshot(snap, effectiveNodeStatePath(ac, scope))
	}
	reloader.apply = func(snap selectorGroupsSnapshot) {
		// Все переменные замыкания (groupSelect, selectorOptions,
		// selectedGroup) читаются и пишутся ТОЛЬКО на UI-потоке: сюда мы
		// попадаем из горутины сбора, и проверять groupSelect до fyne.Do
		// значило бы читать его в гонке с конструктором панели.
		fyne.Do(func() {
			if groupSelect == nil {
				return
			}
			if snap.clearAll {
				// Remote без выбранной машины: собеседника нет, значит нет и
				// групп. Оставить прежние значило бы показывать группы
				// отключённой машины (а на старте — локальные) как её
				// собственные.
				selectorOptions = nil
				selectedGroup = ""
				groupSelect.SetOptions(nil)
				suppressSelectCallback = true
				groupSelect.SetSelected("")
				suppressSelectCallback = false
				if ac.APIService != nil {
					ac.APIService.SetSelectedClashGroupIn(panel.scope, "")
				}
				return
			}
			if snap.err != nil || len(snap.options) == 0 {
				// Читать было нечего (нет config.json, ядро машины ещё не
				// поднялось) — прежний список не трогаем: пустой дропдаун при
				// живой группе хуже, чем чуть устаревший.
				return
			}
			// Обновляем и переменную selectorOptions, и виджет groupSelect
			selectorOptions = snap.options
			setGroupOptions(snap.options)

			// Обновить selectedGroup если текущий выбор больше не доступен
			currentSelected := selectedGroup
			found := false
			for _, opt := range snap.options {
				if opt == currentSelected {
					found = true
					break
				}
			}
			if !found {
				if snap.defaultGroup != "" {
					selectedGroup = snap.defaultGroup
				} else {
					selectedGroup = snap.options[0]
				}
				suppressSelectCallback = true
				groupSelect.SetSelected(selectedGroup)
				suppressSelectCallback = false
			}
			if ac.APIService != nil {
				// Переутверждаем выбор ВСЕГДА, не только при смене: ResetScope
				// (Stop/Start, Deploy) чистит выбор области в APIService, а
				// замыкание и виджет помнят прежнюю группу. Без переутверждения
				// тикер и Refresh ходят с пустой группой при живом дропдауне —
				// список навсегда застревал на «Reading the machine's selector
				// groups…», хотя ручной клик по ↻ (замыкание) работал.
				ac.APIService.SetSelectedClashGroupIn(panel.scope, selectedGroup)
			}
			// Группа исчезла, а её узлы уже на экране — читаем список новой.
			// Тихо: ядро может ещё работать на прежнем конфиге и новой группы
			// не знать.
			if !found && loadedGroup != "" && loadedGroup != selectedGroup &&
				len(ac.APIService.ProxiesViewIn(scope)) > 0 && panel.silentRefresh != nil {
				go panel.silentRefresh(ac)
			}
		})
	}
	updateSelectorList := reloader.Request

	onTestAPIConnection := func() {
		if ac.APIService == nil {
			dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API service is not initialized")) // l10n-exempt: product name
			return
		}
		// Daemon-режим: Clash API нет, управление по gRPC. «Тест» = проверка
		// gRPC-транспорта через загрузку групп; статус показываем как gRPC,
		// без Clash-ошибок.
		// Подключённая машина lxd — тот же gRPC-путь, хотя локальный бэкенд
		// остаётся classic: у remote-конфига Clash API нет, и HTTP-ветка ушла
		// бы на пустой baseURL (`unsupported protocol scheme ""`).
		if grpcPath() {
			go func() {
				_, _, err := EffectiveProxyTransportIn(ac, scope).GroupProxies(ac.APIService.SelectedClashGroupIn(scope))
				// Диагноз «no route to host» ходит в сеть (контрольный dial с
				// таймаутом) — считаем до fyne.Do, вне UI-потока.
				lanHint := lanDenialHint(diagnoseLanDenialFromErr(err))
				fyne.Do(func() {
					if err != nil {
						reportGRPCError(err, lanHint)
						return
					}
					panel.apiStatusLabel.SetText(locale.T("✅ gRPC (daemon)"))
					errorLine.Hide()
					updateSelectorList()
					onLoadAndRefreshProxies()
				})
			}()
			return
		}
		_, _, clashAPIEnabled, _ := EffectiveClashAPIConfigIn(ac, scope)
		if !clashAPIEnabled {
			panel.apiStatusLabel.SetText(locale.T("❌ Clash API Off (Config Error)"))
			dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API is disabled: config error")) // l10n-exempt: product name
			return
		}
		go func() {
			if platform.IsSleeping() {
				return
			}
			baseURL, token, _, _ := EffectiveClashAPIConfigIn(ac, scope)
			var err error
			for attempt := 0; attempt < clashAPITestMaxAttempts; attempt++ {
				if platform.IsSleeping() {
					return
				}
				err = api.TestAPIConnection(baseURL, token)
				if err == nil {
					break
				}
				if errors.Is(err, api.ErrPlatformInterrupt) {
					return
				}
				if attempt < clashAPITestMaxAttempts-1 {
					time.Sleep(clashAPITestRetryInterval)
				}
			}
			fyne.Do(func() {
				if err != nil {
					// Без диалога: проверка идёт и в фоне (после сна, при
					// смене вкладки), и окна копились стопкой. Ошибка — в
					// журнале Diagnostics → Errors и в строке под списком
					// (клик — журнал по теме).
					panel.apiStatusLabel.SetText(locale.T("❌ Clash API Off (Error)"))
					RecordBackgroundError(errorTopicClashAPI, "Clash API", err) // l10n-exempt: product name
					errorLine.Show(errorTopicClashAPI)
					return
				}
				panel.apiStatusLabel.SetText(locale.T("✅ Clash API On"))
				errorLine.Hide()
				// Обновить список селекторов после успешного подключения (sing-box запущен, конфиг загружен)
				updateSelectorList()
				onLoadAndRefreshProxies()
			})
		}()
	}

	onResetAPIState := func() {
		debuglog.InfoLog("proxy_list_panel: Resetting API state.")
		// SPEC 097: сменился источник — список групп берём у новой машины.
		// Сам сброс идёт до перечитывания прокси, поэтому группы успевают
		// обновиться раньше, чем поедет запрос за списком узлов.
		updateSelectorList()
		ac.APIService.SetProxiesListIn(scope, []api.ProxyInfo{})
		ac.APIService.SetActiveProxyNameIn(scope, "")
		ac.APIService.SetSelectedIndexIn(scope, -1)
		selectedProxyNames = make(map[string]struct{})
		selectionAnchorVis = -1
		fyne.Do(func() {
			errorLine.Hide()
			// Пишем в ЛЕЙБЛЫ СВОЕЙ панели, а не в глобальные слоты UIService:
			// «Sing-box is stopped» — про локальное ядро, и на вкладке Remote
			// эта надпись противоречила зелёной машине со статусом started.
			if panel.apiStatusLabel != nil {
				panel.apiStatusLabel.SetText(locale.T("Status: Not running"))
			}
			if panel.listStatusLabel != nil {
				if panel.scope == services.ScopeRemote {
					panel.listStatusLabel.SetText(locale.T("The core on this machine is not running. Press Start in its row."))
				} else {
					panel.listStatusLabel.SetText(locale.T("Sing-box is stopped."))
				}
			}
			if panel.proxiesList != nil {
				panel.proxiesList.Refresh()
			}
			if syncExportShareURIsButtonTooltip != nil {
				syncExportShareURIsButtonTooltip()
			}
			// Update tray menu when API state is reset
			if ac.UIService != nil && ac.UIService.UpdateTrayMenuFunc != nil {
				ac.UIService.UpdateTrayMenuFunc()
			}
		})
	}

	// --- Регистрация колбэков ---
	// Панель держит их у себя (Activate переносит в UIService при выборе её
	// вкладки), а в UIService пишет и сразу: первая построенная панель должна
	// быть рабочей ещё до первого переключения вкладок.
	panel.refreshAPI = onTestAPIConnection
	panel.resetAPIState = onResetAPIState
	// Очистка при отключении: тот же сброс состояния, но статус-строка
	// объясняет причину пустого списка — машина отключена, а не ядро упало.
	panel.clear = func() {
		onResetAPIState()
		fyne.Do(func() {
			if panel.listStatusLabel != nil {
				panel.listStatusLabel.SetText(locale.T("No machine connected. Pick one on the right and press Connect."))
			}
		})
	}
	// Колбэки панели складываем в неё саму, а в UIService их ставит только
	// Activate — то есть панель ТОЙ вкладки, которую пользователь видит.
	//
	// Раньше их захватывал конструктор, и владельцем оставалась панель,
	// построенная последней (Remote). Из-за этого падение ЛОКАЛЬНОГО ядра
	// дёргало remote-панель: UpdateUI зовёт ResetAPIStateFunc на состоянии
	// «Down», та шла в сеть к машине и перерисовывала список. На отвалившемся
	// роутере (no route to host) это кончалось падением всего приложения.
	// --- Вспомогательная функция для пинга ---
	// Delay in ProxyInfo: >0 = ms, 0 = not pinged, -1 = error (so updateItem shows correct text after list refresh).
	pingProxy := func(proxyName string, button interface{ SetText(string) }) {
		if networksOpen {
			return // у NETWORKS замера задержки нет
		}
		// Замер принадлежит группе, в которой нажат (SPEC 202).
		pingGroup := loadedGroup
		go func() {
			if platform.IsSleeping() {
				return
			}
			// Индикация ожидания: ставится ДО запроса и держится минимум
			// пару кадров. Ошибка вроде «outbound not found» приходит за
			// единицы миллисекунд — без этой паузы «…» не успевало
			// отрисоваться, и нажатие выглядело как промах по кнопке.
			fyne.Do(func() { button.SetText(serversDelayPendingText) })
			started := time.Now()
			transport := EffectiveProxyTransportIn(ac, scope)
			delay, err := transport.Delay(proxyName)
			if d := time.Since(started); d < serversDelayMinPending {
				time.Sleep(serversDelayMinPending - d)
			}
			fyne.Do(func() {
				rec := groupDelayRec{Delay: delay}
				if err != nil {
					rec = groupDelayRec{Delay: -1, Err: err.Error()}
				}
				rememberGroupDelay(scope, pingGroup, proxyName, rec)
				if pingGroup != loadedGroup {
					// Ушли на другую группу, пока шёл замер: цифра остаётся
					// за своей группой и в чужой список не попадает.
					return
				}
				proxies := ac.APIService.ProxiesListIn(scope)
				for i := range proxies {
					if proxies[i].Name == proxyName {
						if err != nil {
							proxies[i].Delay = -1
							proxies[i].DelayFromCore = false
							if ac.APIService != nil {
								ac.APIService.SetLastPingErrorIn(scope, proxyName, err.Error())
							}
							button.SetText(locale.T("Error"))
							// Set tooltip immediately so hover shows error without needing a list refresh.
							if tb, ok := button.(interface{ SetToolTip(string) }); ok && ac.APIService != nil {
								tb.SetToolTip(ac.APIService.LastPingErrorIn(scope, proxyName))
							}
							status.SetText(locale.Tf("Delay error: %s", err.Error()))
						} else {
							proxies[i].Delay = delay
							proxies[i].DelayFromCore = false
							if ac.APIService != nil {
								ac.APIService.SetLastPingErrorIn(scope, proxyName, "")
							}
							// Через SetDelay, а не SetText: цвет замера обязан
							// считаться по ЧИСЛУ. Подпись локализована
							// («123 мс»), и получатель, разбирающий её обратно,
							// в русском интерфейсе принимал здоровый узел за
							// ошибку. SetText остаётся для тех приёмников,
							// которым цвет не нужен вовсе.
							if ds, ok := button.(interface{ SetDelay(int64) }); ok {
								ds.SetDelay(delay)
							} else {
								button.SetText(locale.Tf("%d ms", delay))
							}
							if tb, ok := button.(interface{ SetToolTip(string) }); ok {
								tb.SetToolTip("")
							}
							status.SetText(locale.Tf("Delay: %d ms for %s", delay, textnorm.NormalizeProxyDisplay(proxyName)))
						}
						ac.APIService.SetProxiesListIn(scope, proxies)
						break
					}
				}
				if reconcileListSelection != nil {
					reconcileListSelection()
				}
			})
		}()
	}

	// keepVisibleRow — строки, которые не скрываются НИКОГДА.
	//
	// Контракт существующий (был у «глаза», теперь общий с окном фильтров):
	// выделенная строка обязана остаться на месте, иначе человек теряет
	// контекст ровно в тот момент, когда с ней работает; direct-out и
	// активный прокси — аварийный выход и то, через что идёт трафик прямо
	// сейчас, и спрятать их фильтром значит спрятать состояние подключения.
	keepVisibleRow := func(name string) bool {
		if _, sel := selectedProxyNames[name]; sel {
			return true
		}
		if name == "direct-out" {
			return true
		}
		return name != "" && name == ac.APIService.ActiveProxyNameIn(scope)
	}

	// Срез для отображения в списке.
	//
	// Считается ОДИН раз на изменение (фильтра, данных, выделения) и лежит в
	// кэше: widget.List зовёт эту функцию на каждую строку — и в Length, и в
	// updateItem, — а на 500 узлах подписки компиляция регулярки и прогон
	// предиката на строку означали бы сотни тысяч сопоставлений за одну
	// перерисовку.
	//
	// Ключ кэша дешёвый и САМОПРОВЕРЯЮЩИЙСЯ: длина списка, ревизия фильтра,
	// размер выделения, активный прокси и контрольная сумма замеров.
	// Отдельного сигнала «данные поменялись» не заводится — его пришлось бы
	// ставить в девяти местах, где список переписывается, и забытое десятое
	// давало бы вечно устаревший срез (ровно та ошибка, что уже ловилась на
	// кэшах узлов).
	proxiesForListView := func() []api.ProxyInfo {
		if networksOpen {
			return networksRows(networksTags)
		}
		// Без копии (SPEC 197): функцию зовут Length и каждая видимая
		// строка на каждой перерисовке, а срез здесь только читается.
		all := ac.APIService.ProxiesViewIn(scope)
		key := serversViewCacheKey{
			total:     len(all),
			filterRev: serversFilterRev,
			selected:  len(selectedProxyNames),
			active:    ac.APIService.ActiveProxyNameIn(scope),
		}
		for i := range all {
			// Сумма замеров ловит и новый пинг, и смену состава при равной
			// длине; имена в неё не входят намеренно — состав без замеров
			// меняется только вместе с длиной либо активным узлом.
			key.delaySum += all[i].Delay
			// Свой пинг может вернуть то же число, что стояло от ядра: сумма
			// не сдвинется, а пометка обязана уйти.
			if all[i].DelayFromCore {
				key.fromCore++
			}
		}
		if serversViewCacheValid && serversViewCacheState == key {
			return serversViewCache
		}
		// Сводка ДОГОНЯЕТ состав сама, а не только по явному сигналу
		// перезагрузки: авто-обновление вкладки Remote дописывает узлы мимо
		// него, и узел без фасетов выглядел бы для фильтра как «протокол
		// неизвестен» — то есть исчезал бы при активной категории. Пересчёт
		// идёт только на промахе кэша и только когда узлов стало больше, так
		// что файловый разбор (кэшированный по mtime) сюда не зачастит.
		if refreshServersFacets != nil && serversFilter.Active() &&
			len(all) != len(serversFacets.ByName) {
			refreshServersFacets()
		}
		out := applyServersFilter(all, serversFacets.ByName, serversFilter, keepVisibleRow)
		serversViewCache = out
		serversViewCacheState = key
		serversViewCacheValid = true
		return out
	}

	// --- Создание виджета списка ---

	createItem := func() fyne.CanvasObject {
		background := canvas.NewRectangle(color.Transparent)
		background.CornerRadius = 5

		// SPEC 095 — имя и подзаголовок обязаны уместиться в ПРЕЖНЮЮ высоту
		// строки: с ней список был плотным и читался хорошо.
		//
		// Оба текста — canvas.Text, а не widget.Label: Label добавляет
		// вертикальные отступы под размер шрифта темы, и пара таких виджетов
		// удваивает высоту строки. canvas.Text занимает ровно свою строку.
		nameText := canvas.NewText("", theme.Color(theme.ColorNameForeground))
		nameText.TextSize = serversNameTextSize
		nameText.TextStyle.Bold = true

		// Подзаголовок резервирует место ВСЕГДА, даже пустой: widget.List
		// берёт высоту строки из первого созданного элемента, и скрытый
		// подзаголовок сделал бы строки разной высоты.
		// БЕЗ Italic: у эмодзи курсивного глифа нет, Fyne подставляет его из
		// emoji-шрифта с другой базовой линией — значки режима (🎯/⚖️/🔀) и
		// флаги повисали выше наклонного текста. Подзаголовок и так отличим
		// от имени размером и цветом.
		subtitleText := canvas.NewText("", theme.Color(theme.ColorNamePlaceHolder))
		subtitleText.TextSize = serversSubtitleTextSize

		// Иконка info живёт В ПОДСТРОКЕ (правка владельца): обе её позиции —
		// перед текстом и после — создаются здесь ОДИН раз и дальше только
		// показываются/прячутся. widget.List переиспользует строки, и
		// пересборка контейнера на каждом обновлении сломала бы разбор дерева
		// в updateItem.
		subtitleLine := nodewarn.NewInfoSubtitleLine(subtitleText)

		titleBox := container.New(
			tightVBoxLayout{gap: serversTitleSubtitleGap},
			nameText, subtitleLine.Content,
		)

		switchButton := widget.NewButton("▶️", nil)

		rowGutter := canvas.NewRectangle(color.Transparent)
		rowGutter.SetMinSize(fyne.NewSize(components.ScrollbarGutterWidth, 0))

		// Замер — КЛИКАБЕЛЬНЫЙ ЦВЕТНОЙ ТЕКСТ вместо кнопки.
		//
		// widget.Button не позволяет покрасить свой текст: Fyne даёт только
		// Importance, а тот заливает весь фон — число тонет в заливке. Здесь
		// цвет несёт само значение, а клик обрабатывает TapWrap (он же ставит
		// курсор-указатель, чтобы зона читалась как кликабельная).
		delayText := canvas.NewText("", theme.Color(theme.ColorNamePlaceHolder))
		delayText.TextSize = serversDelayTextSize
		delayText.TextStyle.Bold = true
		delayText.Alignment = fyne.TextAlignCenter

		// Фон-подложка: даёт зоне клика видимые границы и постоянную ширину,
		// иначе кнопка ▶ прыгала бы по горизонтали от строки к строке
		// («31 ms» против «1194 ms»).
		delayBackground := canvas.NewRectangle(theme.Color(theme.ColorNameInputBackground))
		delayBackground.CornerRadius = 4
		delayBackground.SetMinSize(fyne.NewSize(serversDelayColumnWidth, serversDelayCellHeight))

		delayTappable := fynewidget.NewTapWrap(
			container.NewStack(delayBackground, container.NewCenter(delayText)), nil)

		buttons := container.NewHBox(delayTappable, switchButton, rowGutter)

		// titleBox без Center: тот сжал бы его по ширине, и длинное имя
		// перестало бы использовать всю строку.
		content := container.NewBorder(
			nil, nil, nil,
			container.NewCenter(buttons),
			titleBox,
		)

		// Padding БЕЗ правой стороны: справа зазор уже даёт rowGutter, и
		// обычный NewPadded складывался с ним в ~18pt вместо 14.
		paddedContent := components.NewListRowPadded(content)
		stack := container.NewStack(background, paddedContent)
		return fynewidget.NewSecondaryTapWrap(stack)
	}

	updateItem := func(id int, o fyne.CanvasObject) {
		proxies := proxiesForListView()
		if id < 0 || id >= len(proxies) {
			return
		}
		proxyInfo := proxies[id]

		wrap := o.(*fynewidget.SecondaryTapWrap)
		stack := wrap.Content.(*fyne.Container)
		background := stack.Objects[0].(*canvas.Rectangle)
		paddedContent := stack.Objects[1].(*fyne.Container)
		content := paddedContent.Objects[0].(*fyne.Container)

		// Border кладёт объекты в порядке [center, right]: titleBox, кнопки.
		titleBox := content.Objects[0].(*fyne.Container)
		nameText := titleBox.Objects[0].(*canvas.Text)
		// Подстрока — не голый текст, а строка с местами под иконку info
		// (createItem): [иконка слева, текст, иконка справа].
		subtitleLine := nodewarn.BindInfoSubtitleLine(titleBox.Objects[1])
		subtitleText := titleBox.Objects[1].(*fyne.Container).Objects[1].(*canvas.Text)

		// content.Objects: [titleBox, центрированные кнопки].
		// buttonsBox: [кликабельный замер, ▶, распорка].
		buttonsCenter := content.Objects[1].(*fyne.Container)
		buttonsBox := buttonsCenter.Objects[0].(*fyne.Container)

		delayTappable := buttonsBox.Objects[0].(*fynewidget.TapWrap)
		delayStack := delayTappable.Content.(*fyne.Container)
		delayBackground := delayStack.Objects[0].(*canvas.Rectangle)
		delayText := delayStack.Objects[1].(*fyne.Container).Objects[0].(*canvas.Text)

		switchButton := buttonsBox.Objects[1].(*widget.Button)

		// NETWORKS: строка узла tailnet — без выбора и замера, на месте
		// задержки состояние узла; нажатие открывает окно узла.
		if networksOpen {
			info := proxyInfo
			nameText.Text = truncateRunes(info.Name, serversNameMaxRunes)
			nameText.Color = theme.Color(theme.ColorNameForeground)
			nameText.Refresh()
			subtitleText.Text = truncateSubtitle(serversNodeSubtitle(ac, info, panel.scope))
			subtitleText.Color = theme.Color(theme.ColorNamePlaceHolder)
			subtitleText.Refresh()
			subtitleLine.Update(nil)
			target := core.TailscaleIn(panel.scope)
			st, ok := ac.TailscaleStatus(target, info.Name)
			word, tone := networksRowState(ac.TailscaleCoreRunning(target), st, ok)
			delayText.Text = word
			delayText.Color = networksToneColor(tone)
			delayText.Refresh()
			delayBackground.FillColor = theme.Color(theme.ColorNameInputBackground)
			delayBackground.Refresh()
			background.FillColor = color.Transparent
			background.Refresh()
			switchButton.Hide()
			delayTappable.OnTapped = nil
			openInfo := func() {
				showNodeInfoWindow(ac, info, effectiveNodeConfigPath(ac, panel.scope), panel.scope)
			}
			wrap.OnPrimary = func(fyne.KeyModifier) { openInfo() }
			wrap.OnSecondary = func(pe *fyne.PointEvent) {
				if ac.UIService == nil || ac.UIService.MainWindow == nil {
					return
				}
				win := ac.UIService.MainWindow
				menu := serversProxyContextMenu(ac, status, win, info, scope, nil)
				widget.NewPopUpMenu(menu, win.Canvas()).ShowAtPosition(pe.AbsolutePosition)
			}
			return
		}
		switchButton.Show()

		// canvas.Text не умеет ellipsis сам — режем по длине, иначе длинное
		// имя растянет строку и вытолкнет кнопки за край.
		//
		// Имя — ЧИСТОЕ. Знака info у него больше нет (правка владельца): имя
		// служит тегом, и всякая приписка к нему читается как часть тега.
		nodeWarns := nodeWarningsFor(ac, proxyInfo.Name, panel.scope)
		nameText.Text = truncateRunes(proxyInfo.DisplayOrName(), serversNameMaxRunes)
		nameText.Color = theme.Color(theme.ColorNameForeground)
		nameText.Refresh()

		// SPEC 095 — подзаголовок из config.json. Узел, которого там нет
		// (гонка перегенерации), просто остаётся без подзаголовка.
		subtitle := serversNodeSubtitle(ac, proxyInfo, panel.scope)
		endpointState, hasEndpointState := panel.endpointStateFor(proxyInfo.Name)
		// Статус WG/AWG — в конце подзаголовка; обрезается состав, а не статус.
		if word := endpointStateShort(endpointState); hasEndpointState && word != "" && subtitle != "" {
			suffix := " · " + word
			subtitle = truncateRunes(subtitle, serversSubtitleMaxRunes-len([]rune(suffix))) + suffix
		}
		// Статус openconnect под демоном (SPEC 167 §2.5): ожидание входа или
		// ошибка — тем же суффиксом; «sign in» на месте замера открывает диалог.
		ocSuffix, ocPending := openConnectRowState(ac, panel.scope, proxyInfo.Name)
		if ocSuffix != "" && subtitle != "" {
			suffix := " · " + ocSuffix
			subtitle = truncateRunes(subtitle, serversSubtitleMaxRunes-len([]rune(suffix))) + suffix
		}
		subtitleText.Text = truncateSubtitle(subtitle)
		subtitleText.Color = theme.Color(theme.ColorNamePlaceHolder)
		subtitleText.Refresh()

		// Иконка info — во второй строке: перед составом у здорового узла, в
		// конце у узла с деградацией (там начало строки занято ❌/⚠).
		subtitleLine.Update(nodeWarns)

		// Замер — цветное число на нейтральной подложке; клик по нему
		// запускает новый замер (обработчик ниже).
		delayText.Text = serversDelayText(proxyInfo.Delay)
		delayText.Color = serversDelayColor(proxyInfo.Delay)
		// Задержку намерило ядро, своего пинга ещё не было: «~» и приглушённый
		// цвет, как в LxBox. После своего замера пометка уходит.
		if proxyInfo.DelayFromCore && proxyInfo.Delay > 0 {
			delayText.Text = serversCoreDelayPrefix + delayText.Text
			delayText.Color = theme.Color(theme.ColorNamePlaceHolder)
		}
		// Выключенный вручную узел — не сломанный: вместо красного Error.
		if hasEndpointState && endpointState.State == services.EndpointStateDisabled {
			delayText.Text = locale.T("off")
			delayText.Color = theme.Color(theme.ColorNamePlaceHolder)
		}
		// Узел Tailscale без действующего exit node: проверка запросом к
		// внешнему адресу к нему неприменима (SPEC 148 §8) — вместо замера
		// «no exit», клик по нему замер не запускает.
		noExit := tailscaleHasNoExit(ac, panel.scope, proxyInfo)
		if noExit {
			delayText.Text = locale.T("no exit")
			delayText.Color = theme.Color(theme.ColorNameWarning)
		}
		if ocPending {
			delayText.Text = locale.T("sign in")
			delayText.Color = theme.Color(theme.ColorNameWarning)
		}
		delayText.Refresh()

		delayBackground.FillColor = theme.Color(theme.ColorNameInputBackground)
		delayBackground.Refresh()

		// Обновляем фон
		if proxyInfo.Name == ac.APIService.ActiveProxyNameIn(scope) {
			background.FillColor = color.NRGBA{R: 144, G: 238, B: 144, A: 128} // Зеленый для активного
		} else if _, sel := selectedProxyNames[proxyInfo.Name]; sel {
			background.FillColor = color.NRGBA{R: 135, G: 206, B: 250, A: 128} // Синий для выделенных (один или несколько)
		} else {
			background.FillColor = color.Transparent
		}
		background.Refresh()

		// Обновляем колбэки кнопок
		proxyNameForCallback := proxyInfo.Name
		rowID := id

		wrap.OnPrimary = func(tapMods fyne.KeyModifier) {
			if applyServersPointerSelection != nil {
				applyServersPointerSelection(rowID, proxyNameForCallback, tapMods)
			}
		}
		wrap.OnSecondary = func(pe *fyne.PointEvent) {
			if ac.UIService == nil || ac.UIService.MainWindow == nil {
				return
			}
			_, inSet := selectedProxyNames[proxyInfo.Name]
			if len(selectedProxyNames) <= 1 || !inSet {
				selectedProxyNames = map[string]struct{}{proxyInfo.Name: {}}
				selectionAnchorVis = rowID
			}
			if refreshServersProxySelectionUI != nil {
				refreshServersProxySelectionUI()
			}

			win := ac.UIService.MainWindow
			// Ретест из меню идёт ТЕМ ЖЕ путём, что клик по числу задержки:
			// одна точка замера, один способ показать «…», ошибку и итог.
			retestSetter := &canvasTextSetter{text: delayText}
			menu := serversProxyContextMenu(ac, status, win, proxyInfo, scope, func() {
				pingProxy(proxyInfo.Name, retestSetter)
			})
			if st, ok := panel.endpointStateFor(proxyInfo.Name); ok {
				enable := st.State == services.EndpointStateDisabled
				tag := proxyInfo.Name
				menu.Items = append(menu.Items, fyne.NewMenuItem(endpointToggleLabel(st), func() {
					panel.toggleEndpointFromMenu(ac, status, tag, enable)
				}))
			}
			pop := widget.NewPopUpMenu(menu, win.Canvas())
			pop.ShowAtPosition(pe.AbsolutePosition)
		}

		// Замер запускается кликом по самому числу — кнопки больше нет.
		// canvas.Text не реализует SetText, поэтому pingProxy получает
		// тонкий адаптер, который заодно перерисовывает текст.
		delaySetter := &canvasTextSetter{text: delayText}
		delayTappable.OnTapped = func() {
			pingProxy(proxyNameForCallback, delaySetter)
		}
		if noExit {
			delayTappable.OnTapped = nil
		}
		if ocPending {
			ocScope, ocTag := panel.scope, proxyNameForCallback
			delayTappable.OnTapped = func() { ShowOpenConnectChallengeFor(ac, ocScope, ocTag) }
		}

		switchButton.OnTapped = func() {
			if ac.APIService == nil {
				dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API service is not initialized")) // l10n-exempt: product name
				return
			}
			_, _, clashAPIEnabled, _ := EffectiveClashAPIConfigIn(ac, scope)
			if !clashAPIEnabled {
				dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API is disabled: config error")) // l10n-exempt: product name
				return
			}
			go func(group string) {
				// Транспорт берётся по области: выбранная машина на Remote,
				// своё ядро на Local.
				err := ac.APIService.SwitchProxyVia(EffectiveProxyTransportIn(ac, scope), scope, group, proxyNameForCallback)
				fyne.Do(func() {
					if err != nil {
						dialogs.ShowError(ac.UIService.MainWindow, err)
						status.SetText(locale.Tf("Switch error: %s", err.Error()))
					} else {
						// Active name already set in APIService.SwitchProxy; pin active row to top like after API load.
						ac.APIService.SetProxiesListIn(scope, reorderWithPinned(ac, scope, ac.APIService.ProxiesListIn(scope)))
						if panel.proxiesList != nil {
							panel.proxiesList.Refresh()
							panel.proxiesList.ScrollToTop()
						}
						if reconcileListSelection != nil {
							reconcileListSelection()
						}
						pingProxy(proxyNameForCallback, delaySetter)
						if panel.listStatusLabel != nil {
							panel.listStatusLabel.SetText(locale.Tf("Switched '%s' to %s", group, textnorm.NormalizeProxyDisplay(proxyNameForCallback)))
						}
					}
				})
			}(selectedGroup)
		}
	}

	proxiesListWidget := widget.NewList(
		func() int { return len(proxiesForListView()) },
		createItem,
		updateItem,
	)

	syncServersListWidgetFromSelection := func() {
		if proxiesListWidget == nil {
			return
		}
		vis := proxiesForListView()
		n := len(selectedProxyNames)
		if n == 0 {
			ac.APIService.SetSelectedIndexIn(scope, -1)
			proxiesListWidget.UnselectAll()
			return
		}
		if n == 1 {
			var onlyName string
			for k := range selectedProxyNames {
				onlyName = k
				break
			}
			for i := range vis {
				if vis[i].Name == onlyName {
					proxiesListWidget.Select(i)
					ac.APIService.SetSelectedIndexIn(scope, i)
					return
				}
			}
			ac.APIService.SetSelectedIndexIn(scope, -1)
			proxiesListWidget.UnselectAll()
			return
		}
		ac.APIService.SetSelectedIndexIn(scope, -1)
		proxiesListWidget.UnselectAll()
	}

	refreshServersSelectionStatus := func() {
		n := len(selectedProxyNames)
		if n == 0 {
			status.SetText(locale.T("No proxy selected"))
			return
		}
		if n == 1 {
			var name string
			for k := range selectedProxyNames {
				name = k
				break
			}
			for _, p := range ac.APIService.ProxiesListIn(scope) {
				if p.Name == name {
					status.SetText(locale.Tf("Selected: %s", p.DisplayOrName()))
					return
				}
			}
			status.SetText(locale.Tf("Selected: %s", textnorm.NormalizeProxyDisplay(name)))
			return
		}
		status.SetText(locale.Tf("Selected: %d proxies", n))
	}

	refreshServersProxySelectionUI = func() {
		syncServersListWidgetFromSelection()
		refreshServersSelectionStatus()
		proxiesListWidget.Refresh()
		if syncExportShareURIsButtonTooltip != nil {
			syncExportShareURIsButtonTooltip()
		}
	}

	applyServersPointerSelection = func(rowID int, proxyName string, tapMods fyne.KeyModifier) {
		if ac.UIService == nil || proxiesListWidget == nil {
			return
		}
		vis := proxiesForListView()
		if rowID < 0 || rowID >= len(vis) {
			return
		}
		mods := tapMods
		if mods == 0 {
			mods = keyModifiers()
		}
		shift := mods&fyne.KeyModifierShift != 0
		toggle := (mods&fyne.KeyModifierControl != 0) || (mods&fyne.KeyModifierSuper != 0)

		if shift && selectionAnchorVis >= 0 && selectionAnchorVis < len(vis) {
			lo, hi := selectionAnchorVis, rowID
			if lo > hi {
				lo, hi = hi, lo
			}
			selectedProxyNames = make(map[string]struct{})
			for i := lo; i <= hi && i < len(vis); i++ {
				selectedProxyNames[vis[i].Name] = struct{}{}
			}
		} else if toggle {
			if _, ok := selectedProxyNames[proxyName]; ok {
				delete(selectedProxyNames, proxyName)
			} else {
				selectedProxyNames[proxyName] = struct{}{}
			}
			selectionAnchorVis = rowID
		} else {
			selectedProxyNames = map[string]struct{}{proxyName: {}}
			selectionAnchorVis = rowID
		}

		refreshServersProxySelectionUI()
	}

	proxiesListWidget.OnSelected = func(id int) {
		vis := proxiesForListView()
		if id >= 0 && id < len(vis) {
			selectedProxyNames = map[string]struct{}{vis[id].Name: {}}
			selectionAnchorVis = id
			ac.APIService.SetSelectedIndexIn(scope, id)
		} else {
			selectedProxyNames = make(map[string]struct{})
			selectionAnchorVis = -1
			ac.APIService.SetSelectedIndexIn(scope, -1)
		}
		refreshServersProxySelectionUI()
	}

	reconcileListSelection = func() {
		if proxiesListWidget == nil {
			return
		}
		all := ac.APIService.ProxiesViewIn(scope)
		for name := range selectedProxyNames {
			found := false
			for i := range all {
				if all[i].Name == name {
					found = true
					break
				}
			}
			if !found {
				delete(selectedProxyNames, name)
			}
		}
		disp := proxiesForListView()
		if selectionAnchorVis < 0 || selectionAnchorVis >= len(disp) {
			selectionAnchorVis = -1
			for i := range disp {
				if _, ok := selectedProxyNames[disp[i].Name]; ok {
					selectionAnchorVis = i
					break
				}
			}
		}
		refreshServersProxySelectionUI()
	}

	panel.proxiesList = proxiesListWidget

	// refreshServersFacets — пересобрать сводку по текущему списку.
	//
	// Здесь и только здесь читаются config.json и state.json ради фильтра:
	// оба разбора кэшированы по mtime, но даже попадание в кэш — это Stat на
	// файл, и делать его на строку списка нельзя.
	refreshServersFacets = func() {
		serversFacets = collectServersFacets(ac, ac.APIService.ProxiesListIn(scope), panel.scope)
	}

	syncServersFilterButton = func() {
		if serversFilterBadge == nil {
			return
		}
		// Признак того, что список неполон, — ТОЧКА в углу кнопки, а не её
		// подсветка: без признака человек, вернувшийся к вкладке через час,
		// читал бы усечённый список как «узлы пропали», а подсвеченная целиком
		// кнопка читалась бы как «нажата» и спорила бы с обычной важностью
		// соседей в ряду (решение владельца).
		serversFilterBadge.SetVisible(serversFilter.Active())
	}

	// applyServersFilterUI — общий хвост любой правки фильтра: сбросить кэш
	// среза, пересчитать его и перерисовать список.
	applyServersFilterUI = func() {
		serversFilterRev++
		serversViewCacheValid = false
		// Иконка «глаза» описывает то, что НА ЭКРАНЕ, а не то, какой кнопкой
		// этого добились: ошибки мог скрыть и сам Тест (см. ExcludesErrors).
		if updatePingErrorsFilterButton != nil {
			updatePingErrorsFilterButton()
		}
		syncServersFilterButton()
		reconcileListSelection()
		if proxiesListWidget != nil {
			proxiesListWidget.Refresh()
		}
		// Сколько строк осталось — В СТРОКЕ СТАТУСА, а не только в заголовке
		// окна: окно человек закрывает, а усечённый список остаётся, и без
		// числа он читается как пропавшие узлы.
		if serversFilter.Active() {
			status.SetText(locale.Tf("Filter: %d of %d shown",
				len(proxiesForListView()), len(ac.APIService.ProxiesListIn(scope))))
		}
	}

	// syncServersFilterGroup — смена Selector group: снимок прежней группы
	// запоминается, у новой восстанавливается свой (LxBox §083).
	syncServersFilterGroup := func(group string) {
		if group == serversFilterGroup {
			return
		}
		if serversFilterGroup != "" {
			serversFilterByGroup[serversFilterGroup] = serversFilter.clone()
		}
		if saved, ok := serversFilterByGroup[group]; ok {
			serversFilter = saved.clone()
		} else {
			serversFilter = newServersFilterState()
		}
		serversFilterGroup = group
		refreshServersFacets()
		applyServersFilterUI()
		if serversFilterWin != nil {
			// Окно открыто на другой группе: у него и состав чипов, и
			// значения полей теперь чужие.
			serversFilterWin.rebuildChips()
			serversFilterWin.refreshTitle()
		}
	}
	panel.syncFilterGroup = syncServersFilterGroup

	// Переменные для отслеживания направления сортировки
	sortNameAscending := true
	sortDelayAscending := true
	// Переменная для отслеживания текущего типа сортировки ("" - нет сортировки, "name" - по имени, "delay" - по задержке)
	currentSortType := ""
	// Сохраненное направление сортировки (используется при восстановлении сортировки)
	savedSortNameAscending := true
	savedSortDelayAscending := true

	// Функция сортировки по имени с указанным направлением
	sortByName := func(ascending bool) {
		proxies := ac.APIService.ProxiesListIn(scope)
		if len(proxies) == 0 {
			return
		}
		sorted := make([]api.ProxyInfo, len(proxies))
		copy(sorted, proxies)
		// Сортировка по имени
		if ascending {
			sort.Slice(sorted, func(i, j int) bool {
				return sorted[i].DisplayOrName() < sorted[j].DisplayOrName()
			})
			status.SetText(locale.T("Sorted by name (A-Z)"))
		} else {
			sort.Slice(sorted, func(i, j int) bool {
				return sorted[i].DisplayOrName() > sorted[j].DisplayOrName()
			})
			status.SetText(locale.T("Sorted by name (Z-A)"))
		}
		currentSortType = "name"
		savedSortNameAscending = ascending // Сохраняем направление для восстановления
		ac.APIService.SetProxiesListIn(scope, reorderWithPinned(ac, scope, sorted))
		// Сортировка меняет порядок при том же delaySum — кэш видимого среза
		// иначе отдаёт прежнюю проекцию до следующего события фильтра/выбора.
		serversViewCacheValid = false
		if panel.proxiesList != nil {
			panel.proxiesList.Refresh()
		}
		reconcileListSelection()
	}

	// Функция сортировки по задержке с указанным направлением
	sortByDelay := func(ascending bool) {
		proxies := ac.APIService.ProxiesListIn(scope)
		if len(proxies) == 0 {
			return
		}
		sorted := make([]api.ProxyInfo, len(proxies))
		copy(sorted, proxies)

		if ascending {
			// Сортировка по задержке (меньше - лучше), прокси без задержки в конец
			sort.Slice(sorted, func(i, j int) bool {
				delayI := sorted[i].Delay
				delayJ := sorted[j].Delay
				// Прокси без задержки (0 или отрицательная) идут в конец
				if delayI <= 0 {
					delayI = 999999
				}
				if delayJ <= 0 {
					delayJ = 999999
				}
				return delayI < delayJ
			})
			status.SetText(locale.T("Sorted by delay (fastest first)"))
		} else {
			// Сортировка по задержке (больше - выше), прокси без задержки в начало
			sort.Slice(sorted, func(i, j int) bool {
				delayI := sorted[i].Delay
				delayJ := sorted[j].Delay
				// Прокси без задержки (0 или отрицательная) идут в начало
				if delayI <= 0 {
					delayI = -1
				}
				if delayJ <= 0 {
					delayJ = -1
				}
				return delayI > delayJ
			})
			status.SetText(locale.T("Sorted by delay (slowest first)"))
		}

		currentSortType = "delay"
		savedSortDelayAscending = ascending // Сохраняем направление для восстановления
		ac.APIService.SetProxiesListIn(scope, reorderWithPinned(ac, scope, sorted))
		serversViewCacheValid = false
		if panel.proxiesList != nil {
			panel.proxiesList.Refresh()
		}
		reconcileListSelection()
	}

	// Функция для применения сохраненной сортировки (присваиваем значение переменной, объявленной ранее)
	applySavedSort = func() {
		if currentSortType == "" {
			return // Сортировка не применялась, оставляем список как есть
		}
		if currentSortType == "name" {
			sortByName(savedSortNameAscending) // Используем сохраненное направление
		} else if currentSortType == "delay" {
			sortByDelay(savedSortDelayAscending) // Используем сохраненное направление
		}
	}

	// --- Функция массового пинга всех прокси ---
	pingAllProxies := func() {
		if networksOpen {
			return // общий замер в NETWORKS недоступен
		}
		if ac.APIService == nil {
			dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API service is not initialized")) // l10n-exempt: product name
			return
		}
		_, _, clashAPIEnabled, _ := EffectiveClashAPIConfigIn(ac, scope)
		if !clashAPIEnabled {
			dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API is disabled: config error")) // l10n-exempt: product name
			return
		}
		proxies := ac.APIService.ProxiesListIn(scope)
		if len(proxies) == 0 {
			status.SetText(locale.T("No proxies to ping"))
			return
		}
		status.SetText(locale.Tf("Pinging %d proxies...", len(proxies)))

		pingGroup := loadedGroup // SPEC 202: замеры — за группой, где запущены
		go func() {
			gen := atomic.AddUint64(&pingAllGeneration, 1)
			transport := EffectiveProxyTransportIn(ac, scope)

			type pingJob struct {
				Name string
			}

			jobs := make(chan pingJob)
			done := make(chan struct{})
			total := len(proxies)
			completed := 0
			concurrency := api.GetPingTestAllConcurrency()
			if concurrency <= 0 {
				concurrency = 1
			}
			if concurrency > total {
				concurrency = total
			}

			worker := func() {
				for job := range jobs {
					delay, err := transport.Delay(job.Name)
					fyne.Do(func() {
						if atomic.LoadUint64(&pingAllGeneration) != gen {
							return
						}
						rec := groupDelayRec{Delay: delay}
						if err != nil {
							rec = groupDelayRec{Delay: -1, Err: err.Error()}
						}
						rememberGroupDelay(scope, pingGroup, job.Name, rec)
						if pingGroup != loadedGroup {
							completed++
							return
						}
						updatedProxies := ac.APIService.ProxiesListIn(scope)
						for j := range updatedProxies {
							if updatedProxies[j].Name == job.Name {
								if err != nil {
									updatedProxies[j].Delay = -1
									updatedProxies[j].DelayFromCore = false
									if ac.APIService != nil {
										ac.APIService.SetLastPingErrorIn(scope, job.Name, err.Error())
									}
								} else {
									updatedProxies[j].Delay = delay
									updatedProxies[j].DelayFromCore = false
									if ac.APIService != nil {
										ac.APIService.SetLastPingErrorIn(scope, job.Name, "")
									}
								}
								break
							}
						}
						ac.APIService.SetProxiesListIn(scope, updatedProxies)
						if panel.proxiesList != nil {
							panel.proxiesList.Refresh()
						}
						reconcileListSelection()
						completed++
						status.SetText(locale.Tf("Pinging %d/%d...", completed, total))
					})
				}
				done <- struct{}{}
			}

			for i := 0; i < concurrency; i++ {
				go worker()
			}

			for _, proxy := range proxies {
				jobs <- pingJob{Name: proxy.Name}
			}
			close(jobs)

			for i := 0; i < concurrency; i++ {
				<-done
			}

			fyne.Do(func() {
				if atomic.LoadUint64(&pingAllGeneration) != gen {
					return
				}
				status.SetText(locale.Tf("Ping test completed for %d proxies", len(proxies)))
			})
		}()
	}

	// --- Сборка всего контента ---
	scrollContainer := container.NewScroll(proxiesListWidget)
	scrollContainer.SetMinSize(fyne.NewSize(0, 300))

	// Кнопка сортировки по алфавиту (слева)
	var sortByNameButton *ttwidget.Button
	sortByNameButton = ttwidget.NewButton("↑", func() {
		// Применяем сортировку с текущим направлением (сохранит его в savedSortNameAscending)
		sortByName(sortNameAscending)
		// Переключаем направление для следующего раза
		sortNameAscending = !sortNameAscending
		// Обновляем иконку для следующего нажатия
		if sortNameAscending {
			sortByNameButton.SetText("↑")
		} else {
			sortByNameButton.SetText("↓")
		}
	})
	sortByNameButton.SetToolTip(locale.T("Sort by name (toggle A–Z / Z–A)"))
	sortNameLabel := widget.NewLabel(locale.T("A…Z"))

	exportShareURIsButton = ttwidget.NewButtonWithIcon("", theme.ContentCopyIcon(), func() {
		if ac.UIService == nil || ac.UIService.MainWindow == nil {
			return
		}
		win := ac.UIService.MainWindow
		// Конфиг своей области: на Remote узлы списка живут в конфиге машины.
		cfgPath := effectiveNodeConfigPath(ac, scope)
		if strings.TrimSpace(cfgPath) == "" {
			dialogs.ShowErrorText(win, locale.T("🖥️ Servers"), locale.T("Config path is not set."))
			return
		}
		allProxies := ac.APIService.ProxiesListIn(scope)
		if len(allProxies) == 0 {
			status.SetText(locale.T("No proxies to ping"))
			return
		}
		visible := proxiesForListView()
		if len(visible) == 0 {
			status.SetText(locale.T("Nothing to export (no rows match the current view)."))
			return
		}
		var rowsForExport []api.ProxyInfo
		if len(selectedProxyNames) > 1 {
			for _, p := range visible {
				if _, ok := selectedProxyNames[p.Name]; ok {
					rowsForExport = append(rowsForExport, p)
				}
			}
			if len(rowsForExport) == 0 {
				status.SetText(locale.T("Nothing to export (no selected rows in the current view)."))
				return
			}
		} else {
			rowsForExport = visible
		}
		tags := make([]string, 0, len(rowsForExport))
		for _, p := range rowsForExport {
			if proxyClashTypeSkippedForShareExport(p) {
				continue
			}
			tags = append(tags, p.Name)
		}
		go func() {
			fyne.Do(func() {
				status.SetText(locale.T("Preparing export…"))
			})
			// hasKey — по всему блоку сразу: подтверждение одно на операцию,
			// а не на каждый узел (иначе экспорт 500-узловой подписки
			// превратился бы в 500 диалогов).
			lines, hasKey, err := config.BuildShareURILinesWithSecretForOutboundTags(cfgPath, tags)
			fyne.Do(func() {
				if err != nil {
					dialogs.ShowError(win, err)
					return
				}
				if len(lines) == 0 {
					dialogs.ShowErrorText(win, locale.T("🖥️ Servers"), locale.T("No share links could be built for this list."))
					return
				}
				fynewidget.ConfirmShareURISecretBulk(win, hasKey, func() {
					// One line per server URI; full block to clipboard.
					clipboardText := strings.Join(lines, "\n")
					if app := fyne.CurrentApp(); app != nil && app.Clipboard() != nil {
						app.Clipboard().SetContent(clipboardText)
					}
					status.SetText(locale.Tf("Clipboard: %d lines (one URI per line)", len(lines)))
				})
			})
		}()
	})
	syncExportShareURIsButtonTooltip = func() {
		if exportShareURIsButton == nil {
			return
		}
		if len(selectedProxyNames) > 1 {
			exportShareURIsButton.SetToolTip(locale.T(tooltipExportUrisSelectedText))
		} else {
			exportShareURIsButton.SetToolTip(locale.T(tooltipExportUrisText))
		}
	}
	syncExportShareURIsButtonTooltip()

	// Кнопка окна фильтров — СПРАВА от копирования ссылок: и то, и другое
	// работает с тем, что сейчас на экране, и стоять они должны рядом.
	//
	// Иконка темы, а не новый глиф: своих знаков вкладка не заводит
	// (память `ui-visuals-approve-first`).
	serversFilterButton = ttwidget.NewButtonWithIcon("", theme.SearchIcon(), func() {
		// Сводка — перед открытием: до первого фильтра её никто не считал (и
		// правильно: файловый разбор ради окна, которое могут не открыть),
		// а окно без чипов выглядело бы пустым.
		if refreshServersFacets != nil {
			refreshServersFacets()
		}
		serversFilterWin = showServersFilterWindow(serversFilterHost{
			State:  func() *serversFilterState { return &serversFilter },
			Facets: func() serversFilterFacets { return serversFacets },
			Apply:  func() { applyServersFilterUI() },
			Counts: func() (int, int) {
				return len(proxiesForListView()), len(ac.APIService.ProxiesListIn(scope))
			},
			Status: func(text string) { status.SetText(text) },
			Closed: func() { serversFilterWin = nil },
		}, serversFilterWin)
	})
	serversFilterButton.SetToolTip(locale.T("Filters…"))
	// Точка-индикатор активного фильтра поверх лупы; сама кнопка остаётся
	// обычной важности (см. syncServersFilterButton).
	serversFilterBadge = fynewidget.NewBadgeDot(serversFilterButton, theme.ColorNameWarning)
	syncServersFilterButton()

	// Кнопки пинга и сортировки по задержке (справа)
	var sortByDelayButton *ttwidget.Button
	sortByDelayButton = ttwidget.NewButton("↑", func() {
		// Применяем сортировку с текущим направлением (сохранит его в savedSortDelayAscending)
		sortByDelay(sortDelayAscending)
		// Переключаем направление для следующего раза
		sortDelayAscending = !sortDelayAscending
		// Обновляем иконку для следующего нажатия
		if sortDelayAscending {
			sortByDelayButton.SetText("↑")
		} else {
			sortByDelayButton.SetText("↓")
		}
	})
	sortByDelayButton.SetToolTip(locale.T("Sort by ping delay (toggle fastest first / slowest first)"))

	filterPingErrorsButton := ttwidget.NewButtonWithIcon("", theme.VisibilityOffIcon(), nil)
	// Default (medium) importance — same gray style as sort arrows and Test in this row.
	updatePingErrorsFilterButton = func() {
		if serversFilter.ExcludesErrors() {
			filterPingErrorsButton.SetIcon(theme.VisibilityIcon())
			filterPingErrorsButton.SetText("")
			filterPingErrorsButton.SetToolTip(locale.T("Show all servers"))
		} else {
			filterPingErrorsButton.SetIcon(theme.VisibilityOffIcon())
			filterPingErrorsButton.SetText("")
			filterPingErrorsButton.SetToolTip(locale.T("Hide servers with ping errors"))
		}
	}
	updatePingErrorsFilterButton()
	setListFilterStatus := func() {
		all := ac.APIService.ProxiesListIn(scope)
		total := len(all)
		avail := 0
		for i := range all {
			if all[i].Delay != -1 {
				avail++
			}
		}
		status.SetText(locale.Tf("Total / Available: %d / %d", total, avail))
	}
	// «Глаз» — ЯРЛЫК к категории «Тест» окна фильтров, а не второе состояние
	// рядом с ней.
	//
	// Два независимых переключателя над одним и тем же рядом строк спорили бы:
	// глаз прячет ошибки, Тест их показывает, и кто победил, зависело бы от
	// того, что нажали последним. Поэтому кнопка не владеет ничем — она
	// ставит поле HideErrors фильтра, и оба переключателя смотрят в него.
	//
	// Обратная связь тоже есть: выбор «ok»/«untested» в окне зажигает глаз,
	// выбор «error» его гасит — иконка всегда описывает то, что на экране.
	filterPingErrorsButton.OnTapped = func() {
		if serversFilter.ExcludesErrors() {
			// Гасим оба пути: если ошибки прятал Тест, снятие одного лишь
			// HideErrors не изменило бы ни строки, и кнопка выглядела бы
			// сломанной.
			serversFilter.SetHideErrors(false)
			if serversFilter.Test == serversTestOK || serversFilter.Test == serversTestUntested {
				serversFilter.SetTest(serversTestAny)
			}
		} else {
			serversFilter.SetHideErrors(true)
		}
		applyServersFilterUI()
		if serversFilterWin != nil {
			serversFilterWin.rebuildChips()
			serversFilterWin.refreshTitle()
		}
		setListFilterStatus()
	}

	pingAllButton := ttwidget.NewButton(locale.T("test"), pingAllProxies)
	pingAllButton.SetToolTip(locale.T("Ping all proxies in this group"))

	// Let the controller trigger ping-all ~5s after VPN connects, so latency
	// in the list is fresh when the user looks. Runs on the UI thread via
	// fyne.Do because AutoPingAfterConnectFunc is called from a time.AfterFunc
	// goroutine deep inside RunningState.Set.
	//
	// This hook is intentionally uncapped — it's also bound to Cmd/Ctrl+P and
	// the /action/ping-all debug-API endpoint, both of which are explicit user
	// requests. The soft cap for the *automatic* (timer-driven) path lives at
	// the timer call sites in controller.go and main.go (resume). See SPEC 039
	// §1.3 / §2.7.
	panel.autoPingAfterConnect = func() {
		fyne.Do(pingAllProxies)
	}

	// Настройки Ping test (endpoint для delay).
	pingSettingsButton := ttwidget.NewButton("⚙", func() {
		currentURL := api.GetPingTestURL()

		// Predefined endpoints with titles from api package.
		endpoints := []api.PingTestEndpoint{
			api.PingTestEndpointGStatic,
			api.PingTestEndpointGoogle,
			api.PingTestEndpointGosuslugi,
			api.PingTestEndpointYaStaticICO,
		}

		// Комбобокс: пресеты в выпадающем списке подставляют свой URL в
		// поле, произвольный адрес вписывается туда же. Подпись под полем
		// называет пресет, с которым совпал текст, или «Custom».
		options := make([]string, 0, len(endpoints))
		for _, ep := range endpoints {
			options = append(options, ep.URL)
		}
		presetHint := widget.NewLabel("")
		presetHint.Importance = widget.LowImportance
		updatePresetHint := func(text string) {
			title := locale.T("Custom")
			for _, ep := range endpoints {
				if strings.TrimSpace(text) == ep.URL {
					title = ep.Title
					break
				}
			}
			presetHint.SetText(title)
		}

		urlEntry := widget.NewSelectEntry(options)
		urlEntry.SetPlaceHolder("https://example.com/generate_204") // l10n-key // l10n-exempt: sample URL
		urlEntry.SetText(currentURL)
		updatePresetHint(currentURL)
		urlEntry.OnChanged = updatePresetHint

		parallelChosen := strconv.Itoa(api.GetPingTestAllConcurrency())
		parallelSelect := widget.NewSelect(pingAllConcurrencyOptions, func(v string) {
			parallelChosen = v
		})
		parallelSelect.SetSelected(parallelChosen)

		parallelRow := container.NewHBox(
			widget.NewLabel(locale.T("Parallel requests (ping all):")),
			parallelSelect,
		)

		// Бюджет одиночной проверки. Показывается в секундах, хранится в
		// миллисекундах: секунды читаются, а ядро и Clash принимают мс.
		timeoutChosen := strconv.Itoa(api.GetPingTestTimeoutMs() / 1000)
		timeoutOptions := pingTestTimeoutOptions
		if !slicesContains(timeoutOptions, timeoutChosen) {
			// Значение не из списка (правка settings.json руками): оно
			// добавляется отдельным пунктом, а не подменяется дефолтом —
			// иначе сохранение диалога, где меняли только URL, молча
			// перетирало бы бюджет пользователя.
			timeoutOptions = append([]string{timeoutChosen}, timeoutOptions...)
		}
		timeoutSelect := widget.NewSelect(timeoutOptions, func(v string) {
			timeoutChosen = v
		})
		timeoutSelect.SetSelected(timeoutChosen)

		timeoutRow := container.NewHBox(
			widget.NewLabel(locale.T("Single test timeout:")),
			timeoutSelect,
			widget.NewLabel(locale.T("s")),
		)

		content := container.NewVBox(
			widget.NewLabel(locale.T("Ping test URL")),
			urlEntry,
			presetHint,
			parallelRow,
			timeoutRow,
			widget.NewLabel(" "),
		)

		d := dialog.NewCustomConfirm(locale.T("Ping test settings"), locale.T("Save"), locale.T("Cancel"), content, func(ok bool) {
			if !ok {
				return
			}
			newURL := currentURL
			if t := strings.TrimSpace(urlEntry.Text); t != "" {
				newURL = t
			}

			prevParallel, prevTimeout := api.GetPingTestAllConcurrency(), api.GetPingTestTimeoutMs()
			api.SetPingTestURL(newURL)
			n, _ := strconv.Atoi(parallelChosen)
			if n == 0 && parallelSelect.Selected != "" {
				n, _ = strconv.Atoi(parallelSelect.Selected)
			}
			api.SetPingTestAllConcurrency(n)
			if secs, err := strconv.Atoi(timeoutChosen); err == nil && secs > 0 {
				api.SetPingTestTimeoutMs(secs * 1000)
			}

			binDir := ac.FileService.Layout.Data.Bin()
			if !saveSettings(ac.UIService.MainWindow, binDir, func(s *locale.Settings) {
				s.PingTestURL = api.GetPingTestURL()
				s.PingTestAllConcurrency = api.GetPingTestAllConcurrency()
				s.PingTestTimeoutMs = api.GetPingTestTimeoutMs()
			}) {
				api.SetPingTestURL(currentURL)
				api.SetPingTestAllConcurrency(prevParallel)
				api.SetPingTestTimeoutMs(prevTimeout)
				return
			}

			status.SetText(locale.Tf("Ping test URL updated: %s", newURL))
		}, ac.UIService.MainWindow)

		d.Show()
	})
	pingSettingsButton.SetToolTip(locale.T("Ping test URL and parallel requests"))

	// Группа кнопок: слева сортировка, справа пинг, настройки и сортировка по задержке
	buttonsRow := container.NewHBox(
		sortByNameButton,
		sortNameLabel,
		exportShareURIsButton,
		serversFilterBadge.Container,
		layout.NewSpacer(),
		filterPingErrorsButton,
		sortByDelayButton,
		pingAllButton,
		pingSettingsButton,
	)

	// Mapping button for showing selector -> currently active outbound (queried from Clash API)
	mapButton := widget.NewButton("⇄", func() {
		if ac.APIService == nil {
			dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API service is not initialized")) // l10n-exempt: product name
			return
		}
		// Гейт «clash_api включён» осмыслен только для classic: в daemon-режиме
		// запросы идут по gRPC-транспорту и от clash_api-секции конфига не
		// зависят (её может вообще не быть).
		if ac.BackendMode() != core.BackendDaemon {
			if _, _, enabled, _ := EffectiveClashAPIConfigIn(ac, scope); !enabled {
				dialogs.ShowErrorText(ac.UIService.MainWindow, "Clash API", locale.T("API is disabled: config error")) // l10n-exempt: product name
				return
			}
		}
		transport := EffectiveProxyTransportIn(ac, scope)

		// Список групп — тот же, что в выпадашке (обновляется через
		// updateSelectorList); до её инициализации — перечитываем из конфига.
		currentSelectorOptions := selectorOptions
		if groupSelect != nil && len(groupSelect.Options) > 0 {
			currentSelectorOptions = groupSelect.Options
		} else if updated, _, err := config.GetSelectorGroupsFromConfig(effectiveNodeConfigPath(ac, scope)); err == nil && len(updated) > 0 {
			currentSelectorOptions = orderSelectorGroups(updated, loadSelectorOrderState(effectiveNodeStatePath(ac, scope)))
		} else if err != nil && !os.IsNotExist(err) {
			debuglog.ErrorLog("proxy_list_panel: failed to get selector groups for runtime window: %v", err)
		}

		// Окно опрашивает ядро само, в фоне (core_runtime_window.go).
		showCoreRuntimeWindow(ac, scope, transport, currentSelectorOptions)
	})
	// subtle importance to avoid visual noise
	mapButton.Importance = widget.LowImportance

	groupSelect = widget.NewSelect(selectorOptions, func(value string) {
		if value == "" {
			return
		}
		// NETWORKS — не группа: список меняется, выбор группы остаётся.
		if networksOption != "" && value == networksOption {
			networksOpen = true
			applyNetworksMode()
			return
		}
		if networksOpen {
			networksOpen = false
			applyNetworksMode()
		}
		selectedGroup = value
		if ac.APIService != nil {
			ac.APIService.SetSelectedClashGroupIn(panel.scope, value)
		}
		// Фильтр переключается ДО выхода по suppressSelectCallback: группа
		// сменилась в любом случае, и её отбор обязан поехать за ней, даже
		// когда сам выбор поставлен программно (восстановление после
		// перечитывания групп).
		if panel.syncFilterGroup != nil {
			panel.syncFilterGroup(value)
		}
		if suppressSelectCallback {
			return
		}
		// Update status to show selected group and last used proxy for the group (if any)
		lastUsed := ac.APIService.LastSelectedProxyForGroupIn(scope, value)
		if lastUsed != "" {
			status.SetText(locale.Tf("Selected group '%s'. Last used proxy: %s", value, textnorm.NormalizeProxyDisplay(lastUsed)))
		} else {
			status.SetText(locale.Tf("Selected group '%s'.", value))
		}
		// Update tray menu when group changes
		if ac.UIService != nil && ac.UIService.UpdateTrayMenuFunc != nil {
			ac.UIService.UpdateTrayMenuFunc()
		}
		// Перезагружаем список под новую группу, если Clash API включён.
		//
		// Критерий — именно ВКЛЮЧЁННОСТЬ API, а не «кто запустил ядро».
		// Раньше здесь стояло ac.RunningState.IsRunning(), и список молча не
		// обновлялся в двух реальных сценариях:
		//   - ядро запущено НЕ лаунчером (tracked PID = -1, isOurProcess=false);
		//   - подключение к чужому sing-box'у через remote endpoint (SPEC 064).
		// В обоих случаях API прекрасно отвечает — пинги идут, список живой, —
		// но флаг ложен, и узлы оставались от ПРЕДЫДУЩЕЙ группы.
		//
		// Защита от «API disabled»-popup'а при холодном старте сохраняется:
		// onLoadAndRefreshProxies показывает диалог, если API выключен, — и
		// именно поэтому проверка стоит ЗДЕСЬ, до вызова.
		if _, _, clashAPIEnabled, _ := EffectiveClashAPIConfigIn(ac, scope); clashAPIEnabled {
			ac.AutoLoadProxies()
			onLoadAndRefreshProxies()
		}
	})
	groupSelect.PlaceHolder = locale.T("Select selector group")
	if selectedGroup != "" {
		suppressSelectCallback = true
		groupSelect.SetSelected(selectedGroup)
		suppressSelectCallback = false
	}

	// SPEC 098: панель начинается сразу с выбора группы. Питание и выбор
	// машины уехали в правую колонку вкладок — там видно, о какой машине
	// речь, тогда как в шапке списка это было неочевидно: дропдаун говорил,
	// чьи прокси показывать, а кнопки управляли «текущей» машиной.
	//
	// Гейр настроек подключения уехал туда же — в блок Core на вкладке Local:
	// он про ЛОКАЛЬНОЕ ядро (движок и сопряжение со своим демоном), и в шапке
	// списка, который может показывать узлы роутера, читался как настройка
	// удалённой машины.
	// Принудительная перезагрузка списка групп. После Deploy ядро на машине
	// перезапускается с новым конфигом, и набор selector-групп меняется — а
	// дропдаун держит тот, что прочитали при соединении. Сам лаунчер за этим
	// не следит: на удалённой машине конфиг могли поменять и мимо него.
	// Отдаём перечитывание групп наружу: после Connect панель машин обязана
	// сначала узнать группы машины и только потом грузить узлы — иначе запрос
	// уходит с пустой группой.
	panel.reloadGroups = updateSelectorList

	reloadGroupsBtn := ttwidget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		updateSelectorList()
		onLoadAndRefreshProxies()
	})
	reloadGroupsBtn.SetToolTip(locale.T("Reload the selector groups from the core"))
	reloadGroupsBtn.Importance = widget.LowImportance

	// Тихое авто-обновление списка узлов удалённой машины (раз в 5 секунд).
	//
	// Поднимается ДО вёрстки строки ниже: пульсирующий значок ставится вместо
	// кнопки только при живом тикере, и порядок здесь решает, какой из двух
	// вариантов попадёт в строку.
	//
	// Группу берём не из замыкания, а из состояния СВОЕЙ области на каждом
	// тике: пользователь мог сменить её в дропдауне, и захваченное на старте
	// значение опрашивало бы уже не ту группу.
	panel.silentRefresh = func(c *core.AppController) {
		if c == nil || c.APIService == nil {
			return
		}
		silentRefreshProxies(c, scope, c.APIService.SelectedClashGroupIn(panel.scope),
			func(group string, fresh []api.ProxyInfo, now string) {
				if loadedGroup != group {
					// На экране ещё список прежней группы: её порядок, цифры
					// и строка статуса к этой не относятся.
					showGroupList(group, fresh, now)
					return
				}
				ac.APIService.SetProxiesListIn(scope, mergePreservingOrder(ac.APIService.ProxiesListIn(scope), fresh))
				ac.APIService.SetActiveProxyNameIn(scope, now)
				if panel.proxiesList != nil {
					panel.proxiesList.Refresh()
				}
			})
	}
	panel.startAutoRefresh(ac)
	panel.startEndpointPoll(ac)

	// На Remote кнопку ↻ подменяет пульсирующий индикатор: он и кнопка (тот же
	// клик), и показ авто-обновления — значок гаснет к моменту запроса и резко
	// возвращается в полную яркость. Отдельного элемента в строке нет, поэтому
	// вёрстка не меняется, а «дыхание» читается боковым зрением.
	//
	// На Local тикера нет — там остаётся обычная кнопка.
	var refreshRight fyne.CanvasObject = reloadGroupsBtn
	if panel.autoRefresh != nil {
		pulse := newRefreshPulse(func() {
			updateSelectorList()
			onLoadAndRefreshProxies()
		}, locale.T("Reload the selector groups from the core"))
		panel.autoRefresh.SetCountdownFunc(pulse.SetCountdown)
		refreshRight = pulse.Object()
	}

	// ↻ прижата к правому краю: это действие над всей панелью (перечитать
	// группы у ядра), а не часть выбора группы. Border разводит их по краям
	// строки, HBox сложил бы всё встык слева.
	groupRow := container.NewBorder(nil, nil, nil, refreshRight,
		container.NewHBox(
			widget.NewLabel(locale.T("Selector group:")), groupSelect, mapButton,
		),
	)
	topControls := container.NewVBox(groupRow, widget.NewSeparator(), buttonsRow)

	// --- NETWORKS: пункт дропдауна, режим списка, опрос состава ---
	//
	// Кнопки сортировки, фильтров, копирования ссылок и замера при NETWORKS
	// скрыты: выбора и замера у псевдо-направления нет (LxBox §579 §1–2).
	networksHidden := []fyne.CanvasObject{
		sortByNameButton, sortNameLabel, exportShareURIsButton,
		serversFilterBadge.Container, filterPingErrorsButton, sortByDelayButton,
		pingAllButton, pingSettingsButton,
	}
	setGroupOptions = func(opts []string) {
		networksOption = ""
		all := opts
		if len(networksTags) > 0 {
			networksOption = networksOptionLabel(opts)
			all = append(append([]string(nil), opts...), networksOption)
		}
		groupSelect.SetOptions(all)
		if networksOpen && networksOption != "" {
			suppressSelectCallback = true
			groupSelect.SetSelected(networksOption)
			suppressSelectCallback = false
		}
	}
	applyNetworksMode = func() {
		for _, o := range networksHidden {
			if networksOpen {
				o.Hide()
			} else {
				o.Show()
			}
		}
		// Show/Hide ребёнка не перекладывает родителей: без явного Refresh
		// Border держит высоту верха от прошлого режима, и вернувшийся ряд
		// кнопок рисуется поверх первой строки списка.
		if panel.Content != nil {
			panel.Content.Refresh()
		}
		serversViewCacheValid = false
		proxiesListWidget.UnselectAll()
		proxiesListWidget.Refresh()
		proxiesListWidget.ScrollToTop()
		if networksOpen {
			status.SetText(locale.Tf("NETWORKS: %d nodes", len(networksTags)))
		}
	}
	// Обе панели: у Remote — узлы NETWORKS выбранной машины по её
	// собранному конфигу и статус её ядра (SPEC 148 §2).
	go watchNetworksDirection(ac, scope, func(tags []string) {
		fyne.Do(func() {
			if !sameStrings(tags, networksTags) {
				networksTags = tags
				if len(tags) == 0 && networksOpen {
					// Узлы пропали (VPN выключен, узел удалён или стал
					// выходом) — снова виден выбранный настоящий список.
					networksOpen = false
					applyNetworksMode()
				}
				setGroupOptions(selectorOptions)
				if !networksOpen {
					suppressSelectCallback = true
					groupSelect.SetSelected(selectedGroup)
					suppressSelectCallback = false
				}
			}
			if networksOpen {
				proxiesListWidget.Refresh()
			}
		})
	})

	// Обертываем status label в контейнер с горизонтальной прокруткой
	// Scroll контейнер ограничит ширину label и добавит прокрутку при необходимости
	statusScroll := container.NewScroll(status)
	statusScroll.Direction = container.ScrollBoth
	// Ограничиваем только высоту, ширина будет ограничена родительским Border контейнером
	statusScroll.SetMinSize(fyne.NewSize(0, status.MinSize().Height))

	contentContainer := container.NewBorder(
		topControls,
		container.NewVBox(statusScroll, errorLine.btn),
		nil,
		nil,
		scrollContainer,
	)

	// Remote без выбранной машины: собеседника нет, и нажимать в панели
	// нечего — любое действие ушло бы в пустоту.
	//
	// Гасим ОРГАНЫ УПРАВЛЕНИЯ, а не саму панель: спрятать её целиком значит
	// отдать всё окно правой колонке, и разметка вкладки скачет туда-сюда при
	// каждом Connect. Каркас стоит на месте, кнопки серые — это и читается как
	// «здесь пока нечего делать». Панель включается по Connect
	// (SetEnabled из machine_list_panel).
	disableable := []fyne.Disableable{groupSelect, mapButton}
	for _, o := range buttonsRow.Objects {
		if d, ok := o.(fyne.Disableable); ok {
			disableable = append(disableable, d)
		}
	}
	panel.setEnabled = func(on bool) {
		for _, d := range disableable {
			if on {
				d.Enable()
			} else {
				d.Disable()
			}
		}
	}
	if scope == services.ScopeRemote {
		if _, _, connected := GetLxdRemoteOverride(); !connected {
			panel.setEnabled(false)
			// Пустой список без объяснения читается как поломка. Говорим, чего
			// не хватает: машина не выбрана.
			status.SetText(locale.T("No machine connected. Pick one on the right and press Connect."))
		}
	}

	panel.Content = contentContainer
	return panel
}

// isUnreachableErr — ошибка означает «до машины не достучались», а не отказ
// на её стороне.
//
// gRPC заворачивает такие сбои в code=Unavailable с сырым transport-текстом
// внутри. Для пользователя разница принципиальна: машина недоступна — чинить
// сеть, а не конфиг, и никакой полезной информации в «Error while dialing»
// для него нет.
func isUnreachableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, marker := range []string{
		"no route to host",
		"connection refused",
		"i/o timeout",
		"network is unreachable",
		"context deadline exceeded",
		"Error while dialing",
		// Установленное соединение оборвалось: сокет со старого адреса
		// после смены сети, перезагрузка машины, наш же сброс сокета по
		// heartbeat (LxdRemoteTransport.Reconnect).
		"error reading from server",
		"connection reset by peer",
		"can't assign requested address",
		"use of closed network connection",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

// ReloadGroups перечитывает selector-группы у активного ядра.
//
// Нужен панели машин: сразу после Connect группы машины ещё не прочитаны, и
// Refresh ушёл бы с пустой группой — ядро отвечало «group "" not found» на
// штатное подключение.
func (p *ProxyListPanel) ReloadGroups() {
	if p != nil && p.reloadGroups != nil {
		p.reloadGroups()
	}
}
