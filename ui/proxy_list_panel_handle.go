// File proxy_list_panel_handle.go — построенная панель списка прокси: её виджеты и
// действия, которые зовут вкладки.
package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core"
	"singbox-launcher/core/services"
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
	// networksPoll — состав NETWORKS (networks_direction.go).
	networksPoll *proxyAutoRefresh

	// refreshChangedRows перерисовывает список, если видимые строки разошлись
	// с данными: любой Refresh рисует всё окно, и тикеры зовут его только на
	// перемену. Только UI-поток.
	refreshChangedRows func()
	// onServersChanged — перемена в списке или выборе; тот, кто показывает
	// используемый сервер вне списка, сверяет своё. Только UI-поток.
	onServersChanged func()
	// errorLine — последняя ошибка связи с ядром.
	errorLine *errorStatusLine
}

// SetTabActive сообщает опросам панели, на экране ли её вкладка.
func (p *ProxyListPanel) SetTabActive(on bool) {
	if p == nil {
		return
	}
	p.endpointPoll.SetTabActive(on)
	p.networksPoll.SetTabActive(on)
}

// SetWindowVisible сообщает опросам панели, видно ли окно.
func (p *ProxyListPanel) SetWindowVisible(on bool) {
	if p == nil {
		return
	}
	p.endpointPoll.SetWindowVisible(on)
	p.networksPoll.SetWindowVisible(on)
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
