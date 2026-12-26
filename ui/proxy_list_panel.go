package ui

import (
	"errors"
	"os"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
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
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/textnorm"
)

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
	status := widget.NewLabel("") // пустая строка места не занимает (statusLineLayout)
	panel.listStatusLabel = status
	// flash — короткий итог действия: через несколько секунд уходит сам.
	flash := func(text string) {
		status.SetText(text)
		time.AfterFunc(serversStatusFlash, func() {
			fyne.Do(func() {
				if status.Text == text {
					status.SetText("")
				}
			})
		})
	}
	panel.errorLine = newErrorStatusLine(ac)
	errorLine := panel.errorLine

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
		groupSelect                    *ttwidget.Select
		suppressSelectCallback         bool
		applySavedSort                 func()                      // Объявляем переменную заранее, значение будет присвоено позже
		pingAllGeneration              uint64                      // инкремент при новом «ping all» — устаревшие воркеры не трогают UI
		selectedProxyNames             = make(map[string]struct{}) // выделение по тегу (устойчиво к фильтру/сортировке)
		selectionAnchorVis             = -1                        // якорь для Shift+клик (индекс в текущем отображаемом списке)
		reconcileListSelection         func()
		applyServersPointerSelection   func(rowID int, proxyName string, tapMods fyne.KeyModifier)
		refreshServersProxySelectionUI func()
		pinging                        = map[string]bool{} // узлы, чей замер сейчас идёт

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

		serversFilterBadge   *fynewidget.BadgeDot
		serversFilterWin     *serversFilterWindow
		applyServersFilterUI func()
		refreshServersFacets func()
		syncGroupTip         func()
		syncServersFilter    func() // точка на лупе и строка «Showing 12 of 40»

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
			panel.apiStatusLabel.SetText(locale.T("gRPC (daemon) · core stopped"))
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
		panel.apiStatusLabel.SetText(locale.T("gRPC unavailable"))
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
		// Сначала — кто используется: по нему и встаёт первая строка.
		ac.APIService.SetActiveProxyNameIn(scope, now)
		ac.APIService.SetProxiesListIn(scope, reorderWithPinned(ac, scope, proxies))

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

		if reconcileListSelection != nil {
			reconcileListSelection()
		}
		if panel.proxiesList != nil {
			panel.proxiesList.ScrollToTop()
		}

		status.SetText("")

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
	// успешного теста связи, клики по ↻), а сбор ходит на диск и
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
					panel.apiStatusLabel.SetText(locale.T("gRPC (daemon)"))
					errorLine.Hide()
					updateSelectorList()
					onLoadAndRefreshProxies()
				})
			}()
			return
		}
		_, _, clashAPIEnabled, _ := EffectiveClashAPIConfigIn(ac, scope)
		if !clashAPIEnabled {
			panel.apiStatusLabel.SetText(locale.T("Clash API Off (Config Error)"))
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
					panel.apiStatusLabel.SetText(locale.T("Clash API Off (Error)"))
					RecordBackgroundError(errorTopicClashAPI, "Clash API", err) // l10n-exempt: product name
					errorLine.Show(errorTopicClashAPI)
					return
				}
				panel.apiStatusLabel.SetText(locale.T("Clash API On"))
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
			serversViewCacheValid = false
			if panel.refreshChangedRows != nil {
				panel.refreshChangedRows()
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
	pingProxy := func(proxyName string) {
		if networksOpen {
			return // у NETWORKS замера задержки нет
		}
		// Замер принадлежит группе, в которой нажат (SPEC 202).
		pingGroup := loadedGroup
		// Индикация ожидания ставится ДО запроса и держится минимум пару
		// кадров. Ошибка вроде «outbound not found» приходит за единицы
		// миллисекунд — без этой паузы «…» не успевало отрисоваться, и нажатие
		// выглядело как промах.
		pinging[proxyName] = true
		panel.refreshChangedRows()
		go func() {
			if platform.IsSleeping() {
				fyne.Do(func() {
					delete(pinging, proxyName)
					panel.refreshChangedRows()
				})
				return
			}
			started := time.Now()
			transport := EffectiveProxyTransportIn(ac, scope)
			delay, err := transport.Delay(proxyName)
			if d := time.Since(started); d < serversDelayMinPending {
				time.Sleep(serversDelayMinPending - d)
			}
			fyne.Do(func() {
				delete(pinging, proxyName)
				rec := groupDelayRec{Delay: delay}
				if err != nil {
					rec = groupDelayRec{Delay: -1, Err: err.Error()}
				}
				rememberGroupDelay(scope, pingGroup, proxyName, rec)
				if pingGroup != loadedGroup {
					// Ушли на другую группу, пока шёл замер: цифра остаётся
					// за своей группой и в чужой список не попадает.
					panel.refreshChangedRows()
					return
				}
				proxies := ac.APIService.ProxiesListIn(scope)
				for i := range proxies {
					if proxies[i].Name != proxyName {
						continue
					}
					proxies[i].Delay = rec.Delay
					proxies[i].DelayFromCore = false
					// Причина ошибки — в подсказке места задержки.
					ac.APIService.SetLastPingErrorIn(scope, proxyName, rec.Err)
					ac.APIService.SetProxiesListIn(scope, proxies)
					break
				}
				reconcileListSelection()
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

	createItem := newServerRow

	rowData := func(info api.ProxyInfo) proxyRowData {
		row := proxyRowData{info: info}
		row.modeMark, row.details = serversNodeDetails(ac, info, panel.scope)
		if networksOpen {
			target := core.TailscaleIn(panel.scope)
			st, ok := ac.TailscaleStatus(target, info.Name)
			row.networks = true
			row.networksWord, row.networksTone = networksRowState(ac.TailscaleCoreRunning(target), st, ok)
			return row
		}
		row.warns = nodeWarningsFor(ac, info.Name, panel.scope)
		if st, ok := panel.endpointStateFor(info.Name); ok {
			row.endpointWord = endpointStateShort(st)
			row.endpointOff = st.State == services.EndpointStateDisabled
		}
		row.ocSuffix, row.ocPending, row.ocError = openConnectRowState(ac, panel.scope, info.Name)
		row.noExit = tailscaleHasNoExit(ac, panel.scope, info)
		row.active = info.Name == ac.APIService.ActiveProxyNameIn(scope)
		_, row.selected = selectedProxyNames[info.Name]
		row.manySelected = len(selectedProxyNames) > 1
		row.pinging = pinging[info.Name]
		if info.Delay == -1 {
			row.pingError = lastPingErr(info.Name)
		}
		return row
	}
	// Что сейчас на экране: строки списка и их число (только UI-поток).
	shownRows := map[fyne.CanvasObject]shownProxyRow{}
	shownLen := 0

	useProxy := func(name string) {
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
			err := ac.APIService.SwitchProxyVia(EffectiveProxyTransportIn(ac, scope), scope, group, name)
			fyne.Do(func() {
				if err != nil {
					dialogs.ShowError(ac.UIService.MainWindow, err)
					status.SetText(locale.Tf("Switch error: %s", err.Error()))
					return
				}
				// Active name already set in APIService.SwitchProxy; pin active row to top like after API load.
				ac.APIService.SetProxiesListIn(scope, reorderWithPinned(ac, scope, ac.APIService.ProxiesListIn(scope)))
				serversViewCacheValid = false
				status.SetText("")
				reconcileListSelection()
				panel.proxiesList.ScrollToTop()
				pingProxy(name)
			})
		}(selectedGroup)
	}

	// showRowMenu — меню правой кнопки: в нём есть всё, что делают кнопки строки.
	showRowMenu := func(rowID int, info api.ProxyInfo, pe *fyne.PointEvent) {
		if ac.UIService == nil || ac.UIService.MainWindow == nil {
			return
		}
		win := ac.UIService.MainWindow
		if networksOpen {
			menu := serversProxyContextMenu(ac, status, win, info, scope, nil, nil)
			widget.NewPopUpMenu(menu, win.Canvas()).ShowAtPosition(pe.AbsolutePosition)
			return
		}
		if _, inSet := selectedProxyNames[info.Name]; len(selectedProxyNames) <= 1 || !inSet {
			selectedProxyNames = map[string]struct{}{info.Name: {}}
			selectionAnchorVis = rowID
		}
		refreshServersProxySelectionUI()

		menu := serversProxyContextMenu(ac, status, win, info, scope,
			func() { useProxy(info.Name) }, func() { pingProxy(info.Name) })
		if st, ok := panel.endpointStateFor(info.Name); ok {
			enable := st.State == services.EndpointStateDisabled
			menu.Items = append(menu.Items, fyne.NewMenuItem(endpointToggleLabel(st), func() {
				panel.toggleEndpointFromMenu(ac, status, info.Name, enable)
			}))
		}
		widget.NewPopUpMenu(menu, win.Canvas()).ShowAtPosition(pe.AbsolutePosition)
	}

	updateItem := func(id int, o fyne.CanvasObject) {
		proxies := proxiesForListView()
		if id < 0 || id >= len(proxies) {
			return
		}
		info := proxies[id]
		row := rowData(info)
		shownRows[o] = shownProxyRow{id: id, data: row}

		do := serverRowActions{
			secondary: func(pe *fyne.PointEvent) { showRowMenu(id, info, pe) },
			info: func() {
				showNodeInfoWindow(ac, info, effectiveNodeConfigPath(ac, panel.scope), panel.scope)
			},
		}
		if row.networks {
			// Строка узла tailnet — без выбора и замера: нажатие открывает
			// окно узла.
			do.tapped = func(fyne.KeyModifier) { do.info() }
		} else {
			do.tapped = func(mods fyne.KeyModifier) { applyServersPointerSelection(id, info.Name, mods) }
			do.use = func() { useProxy(info.Name) }
			do.ping = func() { pingProxy(info.Name) }
			do.signIn = func() { ShowOpenConnectChallengeFor(ac, panel.scope, info.Name) }
		}
		serverRowOf(o).draw(row, do)
	}

	proxiesListWidget := widget.NewList(
		func() int {
			shownLen = len(proxiesForListView())
			return shownLen
		},
		createItem,
		updateItem,
	)
	// Выделение рисует сама строка: своего у виджета списка не остаётся.
	proxiesListWidget.HideSeparators = true
	panel.refreshChangedRows = func() {
		syncServersFilter()
		syncGroupTip()
		if panel.onServersChanged != nil {
			panel.onServersChanged()
		}
		rows := proxiesForListView()
		changed := len(rows) != shownLen
		for _, shown := range shownRows {
			if changed {
				break
			}
			changed = shown.id >= len(rows) || !reflect.DeepEqual(shown.data, rowData(rows[shown.id]))
		}
		if !changed {
			return
		}
		// Заново: Refresh впишет сюда видимые строки, а убранные со своим
		// прежним номером сравнивались бы вечно.
		shownRows = map[fyne.CanvasObject]shownProxyRow{}
		proxiesListWidget.Refresh()
	}

	refreshServersProxySelectionUI = func() {
		index := -1
		if len(selectedProxyNames) == 1 {
			for i, p := range proxiesForListView() {
				if _, ok := selectedProxyNames[p.Name]; ok {
					index = i
					break
				}
			}
		}
		ac.APIService.SetSelectedIndexIn(scope, index)
		panel.refreshChangedRows()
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

	// С клавиатуры (стрелки и пробел) выделение приходит от виджета списка.
	// Свою отметку он снимает сразу: иначе под рамкой строки лежала бы вторая
	// заливка, а повторный пробел не срабатывал.
	proxiesListWidget.OnSelected = func(id int) {
		if vis := proxiesForListView(); id >= 0 && id < len(vis) && !networksOpen {
			selectedProxyNames = map[string]struct{}{vis[id].Name: {}}
			selectionAnchorVis = id
		}
		proxiesListWidget.UnselectAll()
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

	filterOn := false
	filterLine := newServersFilterLine(func() {
		serversFilter = newServersFilterState()
		applyServersFilterUI()
		if serversFilterWin != nil {
			serversFilterWin.rebuildChips()
			serversFilterWin.refreshTitle()
		}
	})
	// Признак того, что список неполон, — ТОЧКА в углу лупы и строка с числом
	// над списком: без них человек, вернувшийся к вкладке через час, читал бы
	// усечённый список как «узлы пропали».
	syncServersFilter = func() {
		on := serversFilter.Active() && !networksOpen
		if on != filterOn {
			filterOn = on
			serversFilterBadge.SetVisible(on)
		}
		total := len(ac.APIService.ProxiesViewIn(scope))
		filterLine.set(on && total > 0, len(proxiesForListView()), total)
	}

	// applyServersFilterUI — общий хвост любой правки фильтра: сбросить кэш
	// среза, пересчитать его и перерисовать список.
	applyServersFilterUI = func() {
		serversFilterRev++
		serversViewCacheValid = false
		reconcileListSelection()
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

	// Действующая сортировка: "" — порядок ядра, "name" — по имени, "delay" —
	// по задержке; она же применяется к каждому следующему списку.
	currentSortType, currentSortAscending := "", true

	// Функция сортировки по имени с указанным направлением
	sortByName := func(ascending bool) {
		proxies := ac.APIService.ProxiesListIn(scope)
		if len(proxies) == 0 {
			return
		}
		sorted := make([]api.ProxyInfo, len(proxies))
		copy(sorted, proxies)
		sort.Slice(sorted, func(i, j int) bool {
			if ascending {
				return sorted[i].DisplayOrName() < sorted[j].DisplayOrName()
			}
			return sorted[i].DisplayOrName() > sorted[j].DisplayOrName()
		})
		ac.APIService.SetProxiesListIn(scope, reorderWithPinned(ac, scope, sorted))
		// Сортировка меняет порядок при том же delaySum — кэш видимого среза
		// иначе отдаёт прежнюю проекцию до следующего события фильтра/выбора.
		serversViewCacheValid = false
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
		}

		ac.APIService.SetProxiesListIn(scope, reorderWithPinned(ac, scope, sorted))
		serversViewCacheValid = false
		reconcileListSelection()
	}

	// Функция для применения сохраненной сортировки (присваиваем значение переменной, объявленной ранее)
	applySavedSort = func() {
		switch currentSortType {
		case "name":
			sortByName(currentSortAscending)
		case "delay":
			sortByDelay(currentSortAscending)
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
			flash(locale.T("No proxies to ping"))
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
				flash(locale.Tf("Ping test completed for %d proxies", len(proxies)))
			})
		}()
	}

	// --- Сборка всего контента ---
	scrollContainer := container.NewScroll(proxiesListWidget)
	scrollContainer.SetMinSize(fyne.NewSize(0, 300))

	copyLinks := func() {
		if ac.UIService == nil || ac.UIService.MainWindow == nil {
			return
		}
		// Видимые строки; выделено несколько — только они.
		var rows []api.ProxyInfo
		for _, p := range proxiesForListView() {
			if _, ok := selectedProxyNames[p.Name]; ok || len(selectedProxyNames) <= 1 {
				rows = append(rows, p)
			}
		}
		// Конфиг своей области: на Remote узлы списка живут в конфиге машины.
		copyServerLinks(ac.UIService.MainWindow, effectiveNodeConfigPath(ac, scope), rows, flash)
	}

	filterButton := fynewidget.NewIconButton(theme.SearchIcon(), locale.T("Search and filters…"), func() {
		// Сводка — перед открытием: до первого фильтра её никто не считал (и
		// правильно: файловый разбор ради окна, которое могут не открыть),
		// а окно без чипов выглядело бы пустым.
		refreshServersFacets()
		serversFilterWin = showServersFilterWindow(serversFilterHost{
			State:  func() *serversFilterState { return &serversFilter },
			Facets: func() serversFilterFacets { return serversFacets },
			Apply:  func() { applyServersFilterUI() },
			Counts: func() (int, int) {
				return len(proxiesForListView()), len(ac.APIService.ProxiesListIn(scope))
			},
			Status: flash,
			Closed: func() { serversFilterWin = nil },
		}, serversFilterWin)
	})
	filterButton.Importance = widget.LowImportance
	serversFilterBadge = fynewidget.NewBadgeDot(filterButton, theme.ColorNameWarning)

	var sortButton *ttwidget.Button
	sortButton = fynewidget.NewIconButton(icons.SortDelay, locale.T("Sort"), func() {
		item := func(text string, icon fyne.Resource, kind string, ascending bool) *fyne.MenuItem {
			mi := fyne.NewMenuItem(text, func() {
				currentSortType, currentSortAscending = kind, ascending
				sortButton.SetIcon(icon)
				applySavedSort()
			})
			mi.Checked = currentSortType == kind && currentSortAscending == ascending
			return mi
		}
		showMenuUnder(sortButton, fyne.NewMenu("",
			item(locale.T("By name, A to Z"), icons.SortName, "name", true),
			item(locale.T("By name, Z to A"), icons.SortNameDesc, "name", false),
			item(locale.T("By ping, fastest first"), icons.SortDelay, "delay", true),
			item(locale.T("By ping, slowest first"), icons.SortDelayDesc, "delay", false),
		))
	})
	sortButton.Importance = widget.LowImportance

	pingAllButton := ttwidget.NewButtonWithIcon(locale.T("Test"), icons.Test, pingAllProxies)
	pingAllButton.SetToolTip(locale.Tf("Ping all servers of this group (%s+P)", platform.ShortcutModifierLabel()))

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

	openCoreRuntime := func() {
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
	}

	// syncGroupTip — подсказка выбора группы: что это и кого в ней выбирали
	// последним.
	syncGroupTip = func() {
		tip := locale.T("Selector group")
		if last := ac.APIService.LastSelectedProxyForGroupIn(scope, selectedGroup); last != "" {
			tip += "\n" + locale.Tf("Last used server: %s", textnorm.NormalizeProxyDisplay(last))
		}
		groupSelect.SetToolTip(tip)
	}
	groupSelect = ttwidget.NewSelect(selectorOptions, func(value string) {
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
		syncGroupTip()
		if suppressSelectCallback {
			return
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

	// Тихое авто-обновление списка узлов удалённой машины (раз в 5 секунд).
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
				merged := mergePreservingOrder(ac.APIService.ProxiesListIn(scope), fresh)
				if ac.APIService.ActiveProxyNameIn(scope) != now { // переключили мимо списка: из трея, с другого компьютера
					ac.APIService.SetActiveProxyNameIn(scope, now)
					merged = reorderWithPinned(ac, scope, merged)
				}
				ac.APIService.SetProxiesListIn(scope, merged)
				// Выбор внутри группы (Now) в ключ среза не входит.
				serversViewCacheValid = false
				panel.refreshChangedRows()
			})
	}
	panel.startAutoRefresh(ac)
	panel.startEndpointPoll(ac)

	remoteIdle := false // Remote без выбранной машины
	var moreButton *ttwidget.Button
	moreButton = fynewidget.NewIconButton(theme.MoreVerticalIcon(), locale.T("More actions"), func() {
		copyText := locale.T("Copy server links")
		if n := len(selectedProxyNames); n > 1 {
			copyText = locale.Tf("Copy links of %d selected", n)
		}
		item := func(text string, icon fyne.Resource, idle bool, run func()) *fyne.MenuItem {
			mi := fyne.NewMenuItemWithIcon(text, icon, run)
			mi.Disabled = remoteIdle && !idle
			return mi
		}
		reload := item(locale.T("Reload groups"), icons.Refresh, true, func() {
			updateSelectorList()
			onLoadAndRefreshProxies()
		})
		runtime := item(locale.T("Core runtime…"), icons.Switch, false, openCoreRuntime)
		if networksOpen {
			showMenuUnder(moreButton, fyne.NewMenu("", reload, runtime))
			return
		}
		showMenuUnder(moreButton, fyne.NewMenu("",
			item(copyText, icons.Copy, false, copyLinks),
			reload,
			item(locale.T("Test settings…"), icons.Settings, false, func() { showPingTestSettings(ac, flash) }),
			runtime,
		))
	})
	moreButton.Importance = widget.LowImportance

	topControls := container.NewVBox(
		container.NewBorder(nil, nil, nil,
			container.NewHBox(serversFilterBadge.Container, sortButton, pingAllButton, moreButton),
			groupSelect),
		filterLine.box,
	)

	// --- NETWORKS: пункт дропдауна, режим списка, опрос состава ---
	//
	// Сортировки, фильтра и замера у псевдо-направления нет (LxBox §579 §1–2).
	networksHidden := []fyne.CanvasObject{serversFilterBadge.Container, sortButton, pingAllButton}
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
		status.SetText("")
		panel.refreshChangedRows()
		proxiesListWidget.ScrollToTop()
	}
	// Обе панели: у Remote — узлы NETWORKS выбранной машины по её
	// собранному конфигу и статус её ядра (SPEC 148 §2).
	panel.networksPoll = networksPoll(ac, scope, func(tags []string) {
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
				panel.refreshChangedRows()
			}
		})
	})

	// Длинное состояние («машина не выбрана…», текст ошибки) переносится на
	// следующую строку: наименьшую ширину окна оно не меняет.
	status.Wrapping = fyne.TextWrapWord

	contentContainer := container.NewBorder(
		topControls,
		container.NewVBox(container.New(statusLineLayout{status}, status), errorLine.btn),
		nil,
		nil,
		scrollContainer,
	)
	syncServersFilter()
	syncGroupTip()

	// Remote без выбранной машины: собеседника нет, и нажимать в панели
	// нечего — любое действие ушло бы в пустоту.
	//
	// Гасим ОРГАНЫ УПРАВЛЕНИЯ, а не саму панель: спрятать её целиком значит
	// отдать всё окно правой колонке, и разметка вкладки скачет туда-сюда при
	// каждом Connect. Каркас стоит на месте, кнопки серые — это и читается как
	// «здесь пока нечего делать». Панель включается по Connect
	// (SetEnabled из machine_list_panel).
	// Перечитать группы в «⋮» можно и без машины.
	disableable := []fyne.Disableable{groupSelect, filterButton, sortButton, pingAllButton}
	panel.setEnabled = func(on bool) {
		remoteIdle = !on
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

	// Рамка строк не касается краёв колонки.
	panel.Content = container.New(layout.NewCustomPaddedLayout(0, 0, theme.Padding(), theme.Padding()), contentContainer)
	return panel
}
