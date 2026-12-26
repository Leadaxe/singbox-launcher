// File launcher_endpoints.go — общие настройки лаунчера (/settings), загрузка
// шаблона и переводов, наборы правил и кэш DNS.
package debugapi

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"singbox-launcher/api"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/locale"
)

// RuleSetFailure — набор правил, который не скачался; прежний файл остался.
type RuleSetFailure struct {
	URL   string `json:"url"`
	Error string `json:"error"`
}

// RuleSetsUpdate — итог загрузки наборов: Added — файла не было.
type RuleSetsUpdate struct {
	Total   int
	Added   int
	Updated int
	Failed  []RuleSetFailure
}

// Autostart — запуск вместе с Windows.
type Autostart struct {
	Supported bool
	Enabled   bool
	Connect   bool   // подключать VPN при входе
	Locked    bool   // лаунчер запущен с повышенными правами: менять нельзя
	OtherExe  string // запускается другая копия
}

// LauncherActions — действия лаунчера, которых нет у состояния; их даёт core.
type LauncherActions struct {
	UpdateRuleSets func(machineID string) (RuleSetsUpdate, error)
	// RefreshSubscription загружает одну сохранённую подписку и заносит ответ в
	// состояние; ErrSubscriptionGone — за время загрузки она стала другой.
	RefreshSubscription func(machineID, id string) (SubscriptionRefresh, error)
	// StateReplaced извещает открытый Конфигуратор: все настройки цели заменены.
	StateReplaced    func(target, machineID string)
	ClearDNSCache    func(machineID string) error
	DownloadTemplate func() (path string, err error)
	DownloadLocales  func() (count int, err error)
	// SettingsChanged — записанные настройки начинают действовать, как после
	// переключателя окна.
	SettingsChanged func(before, after locale.Settings)
	// Storage и SwitchPortable — раздел Storage; второй возвращается сразу, данные
	// переезжают и лаунчер перезапускается после ответа.
	Storage        func() Storage
	SwitchPortable func(on bool)
	Autostart      func() Autostart
	SetAutostart   func(enabled, connect bool) error
	// HideDockSupported, ElevateSupported — есть ли переключатель в этой сборке.
	HideDockSupported bool
	ElevateSupported  bool
}

// EnableLauncherActions подключает действия лаунчера.
func (s *Server) EnableLauncherActions(a LauncherActions) { s.launcher = a }

func (s *Server) launcherEndpoints() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/config/built", ClassRead, true, "Locally built config of this computer", s.handleConfigBuilt},
		{"GET", "/settings", ClassRead, true, "Common settings of the launcher", s.settingsGet},
		{"PATCH", "/settings", ClassChange, true, "Change common settings of the launcher", s.settingsPatch},
		{"POST", "/settings/translations/download", ClassChange, true, "Download the translations of the interface", s.translationsDownload},
		{"POST", "/action/download-template", ClassChange, true, "Download the config template again", s.templateDownload},
	}
}

func writeNoAction(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "this action is not available in this launcher"})
}

// ruleSetsUpdate — POST /state/rules/update-sets.
func (s *Server) ruleSetsUpdate(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	if s.launcher.UpdateRuleSets == nil {
		writeNoAction(w)
		return
	}
	res, err := s.launcher.UpdateRuleSets(acc.owner)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	out := map[string]any{"total": res.Total, "added": res.Added, "updated": res.Updated, "failed": append([]RuleSetFailure{}, res.Failed...)}
	s.finishStateEdit(acc, out)
	writeJSON(w, http.StatusOK, out)
}

// dnsCacheClear — POST /state/dns/cache/clear.
func (s *Server) dnsCacheClear(w http.ResponseWriter, r *http.Request, acc stateAccess) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	if s.launcher.ClearDNSCache == nil {
		writeNoAction(w)
		return
	}
	if err := s.launcher.ClearDNSCache(acc.owner); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) templateDownload(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	if s.launcher.DownloadTemplate == nil {
		writeNoAction(w)
		return
	}
	path, err := s.launcher.DownloadTemplate()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "the template was not downloaded, the previous one stays: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path})
}

func (s *Server) translationsDownload(w http.ResponseWriter, r *http.Request) {
	if !methodAllowed(w, r, http.MethodPost) {
		return
	}
	if s.launcher.DownloadLocales == nil {
		writeNoAction(w)
		return
	}
	count, err := s.launcher.DownloadLocales()
	if err != nil && count == 0 {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "the translations were not downloaded: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "downloaded": count, "languages": languages()})
}

func languages() []string {
	list := append([]string{}, locale.Languages()...)
	sort.Strings(list)
	return list
}

// Поля /settings. Имена — ключи settings.json; autostart и autostart_connect
// живут в самой Windows.
const (
	setLang            = "lang"
	setAutoUpdateOff   = "subscription_auto_update_disabled"
	setAutoPingOff     = "auto_ping_after_connect_disabled"
	setReload          = "default_subscription_reload"
	setMaxNodes        = "default_subscription_max_nodes"
	setSendHWID        = "subscription_send_hwid"
	setHWID            = "hwid"
	setHashModel       = "subscription_device_model_hashed"
	setPingURL         = "ping_test_url"
	setPingParallel    = "ping_test_all_concurrency"
	setPingTimeout     = "ping_test_timeout_ms"
	setStopOnExit      = "daemon_stop_vpn_on_exit"
	setHideDock        = "hide_app_from_dock"
	setElevate         = "elevate_on_start_for_tun"
	setAutostart       = "autostart"
	setAutostartOnline = "autostart_connect"
)

var settingsFields = []string{
	setLang, setAutoUpdateOff, setAutoPingOff, setReload, setMaxNodes, setSendHWID, setHWID, setHashModel,
	setPingURL, setPingParallel, setPingTimeout, setStopOnExit, setHideDock, setElevate, setAutostart, setAutostartOnline,
}

// settingsView — действующие значения. Полей, которых у этой системы нет, нет и в
// ответе.
func (s *Server) settingsView() map[string]any {
	st := locale.LoadSettings(s.facade.GetLayout().Data.Bin())
	out := map[string]any{
		setLang: locale.GetLang(), "languages": languages(),
		setAutoUpdateOff: st.SubscriptionAutoUpdateDisabled,
		setAutoPingOff:   st.AutoPingAfterConnectDisabled,
		setReload:        st.DefaultSubscriptionReload,
		setMaxNodes:      st.DefaultSubscriptionMaxNodes,
		setSendHWID:      st.ShouldSendHWID(),
		setHWID:          st.HWID,
		setHashModel:     st.SubscriptionDeviceModelHashed,
		setPingURL:       api.GetPingTestURL(),
		setPingParallel:  api.GetPingTestAllConcurrency(),
		setPingTimeout:   api.GetPingTestTimeoutMs(),
		setStopOnExit:    st.DaemonStopVPNOnExit,
	}
	if s.launcher.HideDockSupported {
		out[setHideDock] = st.HideAppFromDock
	}
	if s.launcher.ElevateSupported {
		out[setElevate] = st.ShouldElevateOnStartForTun()
	}
	if s.launcher.Autostart != nil {
		if a := s.launcher.Autostart(); a.Supported {
			out[setAutostart], out[setAutostartOnline] = a.Enabled, a.Enabled && a.Connect
			if a.OtherExe != "" {
				out["autostart_other_copy"] = a.OtherExe
			}
		}
	}
	return out
}

func (s *Server) settingsGet(w http.ResponseWriter, r *http.Request) {
	if methodAllowed(w, r, http.MethodGet) {
		writeJSON(w, http.StatusOK, map[string]any{"settings": s.settingsView()})
	}
}

func (s *Server) settingsPatch(w http.ResponseWriter, r *http.Request) {
	fields, ok := readFields(w, r, http.MethodPatch, settingsFields...)
	if !ok {
		return
	}
	edits, autostart, err := s.readSettings(fields)
	if err != nil {
		writeStateEditError(w, err)
		return
	}
	if autostart != nil {
		if err := s.launcher.SetAutostart(autostart.Enabled, autostart.Connect); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "start with Windows was not changed: " + err.Error()})
			return
		}
	}
	if len(edits) > 0 {
		var before, after locale.Settings
		if err := locale.UpdateSettings(s.facade.GetLayout().Data.Bin(), func(st *locale.Settings) {
			before = *st
			for _, edit := range edits {
				edit(st)
			}
			after = *st
		}); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		if s.launcher.SettingsChanged != nil {
			s.launcher.SettingsChanged(before, after)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": s.settingsView()})
}

// readSettings проверяет присланное; ничего не пишется, пока не годится всё.
// null у поля — встроенное умолчание, у hwid — новый случайный.
func (s *Server) readSettings(f stateedit.Fields) (edits []func(*locale.Settings), autostart *Autostart, err error) {
	bad := func(field, text string) error { return &stateedit.FieldError{Field: field, Msg: text} }
	set := func(edit func(*locale.Settings)) { edits = append(edits, edit) }
	// flag — выключатель; def — что значит null.
	flag := func(name string, def bool, put func(st *locale.Settings, on bool)) error {
		if _, ok := f[name]; !ok {
			return nil
		}
		on, err := f.Flag(name)
		if err != nil {
			return err
		}
		v := def
		if on != nil {
			v = *on
		}
		set(func(st *locale.Settings) { put(st, v) })
		return nil
	}
	// number — целое; null — 0.
	number := func(name string) (int, error) {
		if string(f[name]) == "null" {
			return 0, nil
		}
		n := 0
		if err := json.Unmarshal(f[name], &n); err != nil {
			return 0, bad(name, name+" must be a whole number or null")
		}
		return n, nil
	}
	has := func(name string) bool { _, ok := f[name]; return ok }

	if has(setLang) {
		code, err := f.Text(setLang)
		if err != nil {
			return nil, nil, err
		}
		if !contains(locale.Languages(), code) {
			return nil, nil, bad(setLang, "no such language; available: "+strings.Join(languages(), ", ")+". More come with POST /settings/translations/download")
		}
		set(func(st *locale.Settings) { st.Lang = code })
	}
	if has(setReload) {
		text, err := f.Text(setReload)
		if err != nil {
			return nil, nil, err
		}
		if !services.ValidDefaultReload(text) {
			return nil, nil, bad(setReload, setReload+" must be a duration such as 4h or 30m; empty — the built-in one")
		}
		set(func(st *locale.Settings) { st.DefaultSubscriptionReload = text })
	}
	if has(setMaxNodes) {
		n, err := number(setMaxNodes)
		if err != nil {
			return nil, nil, err
		}
		if n != 0 {
			got, clamped, ok := services.ParseDefaultMaxNodes(strconv.Itoa(n))
			if !ok || clamped {
				return nil, nil, bad(setMaxNodes, setMaxNodes+" must be from 1 to "+strconv.Itoa(configtypes.MaxNodesPerSubscription)+"; 0 — the built-in one")
			}
			n = got
		}
		set(func(st *locale.Settings) { st.DefaultSubscriptionMaxNodes = n })
	}
	if has(setHWID) {
		id, err := f.Text(setHWID)
		if err != nil {
			return nil, nil, err
		}
		if string(f[setHWID]) == "null" {
			id = locale.GenerateUUIDv4()
		}
		if !services.LooksLikeUUID(id) {
			return nil, nil, bad(setHWID, "hwid must look like 01234567-89ab-4def-8123-456789abcdef; null — a new random one")
		}
		set(func(st *locale.Settings) { st.HWID = id })
	}
	if has(setPingURL) {
		url, err := f.Text(setPingURL)
		if err != nil {
			return nil, nil, err
		}
		if url != "" && url != api.GetPingTestURL() && !stateedit.ValidCheckURL(url) {
			return nil, nil, bad(setPingURL, setPingURL+" must be "+stateedit.CheckURLKind+"; null — the built-in one")
		}
		set(func(st *locale.Settings) { st.PingTestURL = url })
	}
	if has(setPingParallel) {
		n, err := number(setPingParallel)
		if err != nil {
			return nil, nil, err
		}
		if n != 0 && !api.ValidPingTestAllConcurrency(n) {
			return nil, nil, bad(setPingParallel, setPingParallel+" must be 1, 5, 10, 20, 50 or 100; null — the built-in one")
		}
		set(func(st *locale.Settings) { st.PingTestAllConcurrency = n })
	}
	if has(setPingTimeout) {
		n, err := number(setPingTimeout)
		if err != nil {
			return nil, nil, err
		}
		if n != 0 && (n < api.MinPingTestTimeoutMs || n > api.MaxPingTestTimeoutMs) {
			return nil, nil, bad(setPingTimeout, setPingTimeout+" must be from "+strconv.Itoa(api.MinPingTestTimeoutMs)+" to "+strconv.Itoa(api.MaxPingTestTimeoutMs)+" milliseconds; null — the built-in one")
		}
		set(func(st *locale.Settings) { st.PingTestTimeoutMs = n })
	}
	for _, x := range []struct {
		name      string
		def       bool
		supported bool
		where     string
		put       func(st *locale.Settings, on bool)
	}{
		{setAutoUpdateOff, false, true, "", func(st *locale.Settings, on bool) { st.SubscriptionAutoUpdateDisabled = on }},
		{setAutoPingOff, false, true, "", func(st *locale.Settings, on bool) { st.AutoPingAfterConnectDisabled = on }},
		{setSendHWID, true, true, "", func(st *locale.Settings, on bool) { st.SubscriptionSendHWID = &on }},
		{setHashModel, false, true, "", func(st *locale.Settings, on bool) { st.SubscriptionDeviceModelHashed = on }},
		{setStopOnExit, false, true, "", func(st *locale.Settings, on bool) { st.DaemonStopVPNOnExit = on }},
		{setHideDock, false, s.launcher.HideDockSupported, "macOS", func(st *locale.Settings, on bool) { st.HideAppFromDock = on }},
		{setElevate, true, s.launcher.ElevateSupported, "64-bit Windows", func(st *locale.Settings, on bool) { st.ElevateOnStartForTun = &on }},
	} {
		if has(x.name) && !x.supported {
			return nil, nil, bad(x.name, x.name+" works only on "+x.where)
		}
		if err := flag(x.name, x.def, x.put); err != nil {
			return nil, nil, err
		}
	}
	if has(setAutostart) || has(setAutostartOnline) {
		if autostart, err = s.readAutostart(f); err != nil {
			return nil, nil, err
		}
	}
	return edits, autostart, nil
}

func (s *Server) readAutostart(f stateedit.Fields) (*Autostart, error) {
	bad := func(field, text string) error { return &stateedit.FieldError{Field: field, Msg: text} }
	var next Autostart
	if s.launcher.Autostart != nil {
		next = s.launcher.Autostart()
	}
	switch {
	case !next.Supported || s.launcher.SetAutostart == nil:
		return nil, bad(setAutostart, "autostart works only on 64-bit Windows")
	case next.Locked:
		return nil, bad(setAutostart, "autostart cannot be changed while the launcher runs with administrator rights: start it as usual")
	}
	for name, field := range map[string]*bool{setAutostart: &next.Enabled, setAutostartOnline: &next.Connect} {
		if _, ok := f[name]; !ok {
			continue
		}
		on, err := f.Flag(name)
		if err != nil {
			return nil, err
		}
		*field = on != nil && *on
	}
	if next.Connect && !next.Enabled {
		if _, asked := f[setAutostartOnline]; asked {
			return nil, bad(setAutostartOnline, "autostart_connect needs autostart: send both as true")
		}
		next.Connect = false
	}
	return &next, nil
}
