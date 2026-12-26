package locale

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// Settings represents the launcher settings stored in bin/settings.json.
type Settings struct {
	Lang string `json:"lang"`
	// PingTestURL — endpoint для Clash GET /proxies/{name}/delay (query url); пусто = не переопредлять дефолт api.
	PingTestURL string `json:"ping_test_url,omitempty"`
	// PingTestAllConcurrency — число параллельных delay-запросов для «test» на вкладке Servers; 0 = не переопредлять.
	PingTestAllConcurrency int `json:"ping_test_all_concurrency,omitempty"`
	// PingTestTimeoutMs — бюджет одиночного url-теста, мс; 0 = дефолт api
	// (api.DefaultPingTestTimeoutMs). Общий для обычного пинга и послойной
	// пробы цепочки: разные бюджеты сделали бы их цифры несравнимыми.
	PingTestTimeoutMs int `json:"ping_test_timeout_ms,omitempty"`
	// SubscriptionAutoUpdateDisabled — пользователь явно выключил автоматическое обновление
	// подписок. По умолчанию (отсутствует / false) — автообновление включено, как раньше.
	// Manual Update всегда работает независимо от флага.
	SubscriptionAutoUpdateDisabled bool `json:"subscription_auto_update_disabled,omitempty"`
	// AutoPingAfterConnectDisabled — выключить автопинг нод через 5с после старта VPN.
	// По умолчанию (отсутствует / false) — автопинг включён. Ручная «test» всегда работает.
	AutoPingAfterConnectDisabled bool `json:"auto_ping_after_connect_disabled,omitempty"`
	// AutoPingAfterConnectMaxProxies — soft cap: если в списке нод больше этого
	// числа, автопинг при connect пропускается (ручная «Test» работает всегда).
	// 0 / отсутствует — использовать встроенный дефолт (services.DefaultAutoPingMaxProxies).
	// Положительный int — переопределить (например, 300 для мощного железа).
	// Поле появилось после field-report на 0.8.7+: на ~500 нод авто-пинг через 5с
	// после connect перегружал TUN-стек и подвешивал игры. См. SPEC 039 §1.3.
	AutoPingAfterConnectMaxProxies int `json:"auto_ping_after_connect_max_proxies,omitempty"`
	// MixinHintsOff — подсказки пути в форме миксина выключены.
	MixinHintsOff bool `json:"mixin_hints_off,omitempty"`
	// DebugAPIEnabled — пользователь явно включил локальный HTTP debug-API
	// (127.0.0.1:9263 по умолчанию). Off by default.
	DebugAPIEnabled bool `json:"debug_api_enabled,omitempty"`
	// DebugAPIToken — Bearer-токен для debug-API. Генерируется при первом
	// включении, больше не меняется (кроме явной регенерации через UI).
	DebugAPIToken string `json:"debug_api_token,omitempty"`
	// DebugAPIPort — порт для debug-API; 0 / отсутствует означает DefaultPort.
	DebugAPIPort int `json:"debug_api_port,omitempty"`
	// LastTemplateLauncherVersion — версия лаунчера, которая в последний раз
	// успешно скачала bin/wizard_template.json. На старте сравнивается с
	// текущей AppVersion: если меньше → шаблон этой версии скачивается и
	// заменяет протухший (формат шаблона мог разойтись между версиями), старый
	// до того не трогается. См. SPEC 046, core.RefreshTemplateIfStale.
	LastTemplateLauncherVersion string `json:"last_template_launcher_version,omitempty"`
	// LastLocaleLauncherVersion — версия лаунчера, которая в последний раз
	// обновила bin/locale/*.json. Апдейт заменяет только бинарь (bin/
	// сохраняется), поэтому после смены механики ключей (SPEC 111) старый
	// каталог молча давал английский UI. При несовпадении с AppVersion
	// локали докачиваются в фоне один раз — тот же приём, что у шаблона
	// (SPEC 046, LastTemplateLauncherVersion).
	LastLocaleLauncherVersion string `json:"last_locale_launcher_version,omitempty"`

	// LastLauncherVersion / LastCoreVersion — версии, которые лаунчер видел
	// в ПРОШЛЫЙ запуск (SPEC 132, core/maintenance): своя и ядра.
	//
	// Отдельно от LastTemplateLauncherVersion: та отвечает за свежесть
	// шаблона, и чужая логика на ней завела бы одно поле на два несвязанных
	// смысла.
	//
	// Версия ядра — та, что сообщает САМ БИНАРЬ (`sing-box version`): ядро
	// меняется независимо от лаунчера, в том числе подменой файла руками
	// мимо кнопки обновления.
	//
	// Пусто = отметки ещё не было: записывается текущая версия БЕЗ события
	// (объявлять смену не на чем). Смысл отметок — сделать «а что у вас
	// менялось?» видимым в логе релиза, который пишет только WARN; список
	// сервисных работ на этих событиях пока пуст.
	LastLauncherVersion string `json:"last_launcher_version,omitempty"`
	LastCoreVersion     string `json:"last_core_version,omitempty"`

	// ConfigDataRoot — DataDir, с которым config.json собран в последний раз
	// (SPEC 135 §3.5). config.json держит абсолютные пути (.srs, tailscale):
	// после смены корня данных (миграция, portable, переменная окружения,
	// перенос руками) они ложны. На старте несовпадение с текущим DataDir
	// форсирует пересборку (core.RefreshTemplateIfStale); пишется после
	// каждой успешной сборки. Пусто — сборки ещё не было.
	ConfigDataRoot string `json:"config_data_root,omitempty"`

	// ConfigCoreVersion — версия ядра, под которую config.json собран в
	// последний раз. Ядро сменилось (кнопка, файл положен руками) — перед
	// запуском конфиг собирается заново: ключ, который одно ядро знает,
	// другое отвергает вместе со всем конфигом. Пусто — не записана, сборка
	// перед запуском тоже нужна.
	ConfigCoreVersion string `json:"config_core_version,omitempty"`
	// CoreChoice — линия ядра, которую человек выбрал сам: "1.14" или "1.15";
	// пусто — не выбирал.
	CoreChoice string `json:"core_choice,omitempty"`

	// ConfigStatePrint — отпечаток настроек (state.SettingsPrint), из которых
	// собран config.json. Не совпал с настройками на диске — конфиг устарел,
	// и это видно после любого перезапуска: сама отметка «устарел» живёт в
	// памяти. Пусто — неизвестно, перед запуском ядра конфиг собирается заново.
	ConfigStatePrint string `json:"config_state_print,omitempty"`

	// FirstRunNoticeShown — одноразовое уведомление «данных предыдущей
	// версии не найдено» (SPEC 135 §3.4) уже показано. Ставится сразу после
	// показа; до тех пор уведомление всплывает на каждом старте, где в
	// DataDir нет state.json и мигрировать нечего.
	FirstRunNoticeShown bool `json:"first_run_notice_shown,omitempty"`

	// HiddenDataNoticeShown — пользователь отказался (Cancel) переключиться
	// на данные, найденные в системном каталоге при включённом portable.txt
	// (SPEC 135, paths.HiddenSystemData). Больше не спрашивать.
	HiddenDataNoticeShown bool `json:"hidden_data_notice_shown,omitempty"`

	// StorageLeftover — что переключатель Portable не смог стереть на
	// старом месте (SPEC 135 §4.2, paths.SwitchReport.Leftover). Пишется в
	// settings.json НОВОГО места сразу после переезда; раздел Storage
	// показывает его строкой, очистка (§4.3) удаляет как остаток переезда.
	// Пусто — остатка нет. Путь абсолютный.
	StorageLeftover string `json:"storage_leftover,omitempty"`

	// HWID — random UUIDv4 идентификатор устройства, отправляемый в
	// `X-Hwid` заголовке при каждом fetch'е подписки. Lazy-generated
	// (EnsureHWID): пустой строкой при первой инсталляции → генерируется и
	// persist'ится на следующем Save. Пользователь может редактировать
	// в Settings tab чтобы перенести HWID между установками (для HWID-binding
	// провайдеров — иначе re-install съест ещё один device slot). См. SPEC 061.
	HWID string `json:"hwid,omitempty"`

	// SubscriptionSendHWID — отключает отправку всех 4 X-Hwid-* заголовков
	// в subscription requests. *bool семантика: nil → дефолт (true, шлём),
	// явный false → выключено. Различение нужно чтобы UI checkbox после
	// первого тика не "забывал" пользовательский выбор. См. SPEC 061 §4.
	SubscriptionSendHWID *bool `json:"subscription_send_hwid,omitempty"`

	// SubscriptionDeviceModelHashed — если true, в `X-Device-Model` уходит
	// sha256(model)[:16] (8 байт hex) вместо raw `MacBookPro18,1`.
	// Провайдер всё ещё видит стабильный device-ID, но не leak'ает hardware
	// family. См. SPEC 061 §4.
	SubscriptionDeviceModelHashed bool `json:"subscription_device_model_hashed,omitempty"`

	// --- Daemon-режим ядра (macOS, lxd) -----------------------------------
	//
	// CoreBackendMode — движок ядра: "" / "classic" — исторический spawn
	// `sing-box run`; "daemon" — управление долгоживущим демоном
	// `sing-box lxd` (gRPC + admin REST). Только macOS.
	CoreBackendMode string `json:"core_backend_mode,omitempty"`
	// DaemonAddress — host:port управляющего канала демона (из приглашения
	// либо дефолт 127.0.0.1:9091 при установке службы лаунчером).
	DaemonAddress string `json:"daemon_address,omitempty"`
	// DaemonServerFingerprint — SHA-256 пин серверного сертификата демона
	// (lowercase hex, из приглашения). Пусто = plain h2c (dev, без TLS).
	DaemonServerFingerprint string `json:"daemon_server_fingerprint,omitempty"`
	// DaemonSecret — Bearer-секрет управляющего канала. Генерируется
	// лаунчером при установке службы; для чужого демона может быть введён
	// вручную. Локальная машина = trust boundary (см. модель state.json),
	// поэтому хранение в settings.json — осознанное решение.
	DaemonSecret string `json:"daemon_secret,omitempty"`
	// DaemonStopVPNOnExit — останавливать ли ядро в демоне при выходе из
	// лаунчера. Default false: выход из лаунчера НЕ трогает VPN — главное
	// UX-преимущество daemon-режима.
	DaemonStopVPNOnExit bool `json:"daemon_stop_vpn_on_exit,omitempty"`
	// DaemonUnsafeNoticeVersion — версия лаунчера, на которой показано
	// модальное предупреждение «служба демона запускает файл, который может
	// подменить пользователь» (SPEC 136 §6). Одно предупреждение на версию:
	// плашка на вкладке LOCAL остаётся до ремонта, модальное окно — нет.
	DaemonUnsafeNoticeVersion string `json:"daemon_unsafe_notice_version,omitempty"`
	// DaemonSystemProxy — метка владения системным прокси в daemon-режиме на
	// Windows (SPEC 141 §7): строка сервера (`http://127.0.0.1:<порт>`),
	// которую лаунчер поставил в WinINet пользователя. «Снять своё» снимает
	// прокси, только если в HKCU стоит ровно она; иначе стирается метка.
	// Пусто — лаунчер прокси не ставил. На macOS прокси ставит ядро.
	DaemonSystemProxy string `json:"daemon_system_proxy,omitempty"`

	// HideAppFromDock — пункт трея «Скрыть из Dock» (macOS). Пишется при
	// каждом переключении пункта, применяется на старте: до этого поля
	// состояние жило только в памяти и терялось при перезапуске (issue #112).
	// На других платформах поле игнорируется (Dock есть только у macOS).
	HideAppFromDock bool `json:"hide_app_from_dock,omitempty"`

	// ElevateOnStartForTun — Windows x64/arm64 (дополнение 24.09 к SPEC 139):
	// при включённом TUN лаунчер без прав сразу перезапускается с повышением.
	// *bool: nil → дефолт (true), явный false — стартовать без прав и
	// спрашивать при Start (диалог SPEC 139 §4).
	ElevateOnStartForTun *bool `json:"elevate_on_start_for_tun,omitempty"`

	// --- Умолчания подписок (SPEC 118 Т1) ---------------------------------
	//
	// Умолчания reload/max_nodes — поведение лаунчера, одни на все состояния
	// мастера: с v7 они живут здесь, а не в state.json. Первый перенос из
	// старого состояния (миграция v6→v7, шаг 8) заполняет их, только если
	// пользователь ещё не выставил свои.
	//
	// DefaultSubscriptionReload — интервал автообновления подписки по
	// умолчанию (форма прежнего Defaults.Reload, например "4h"); пусто =
	// встроенный дефолт.
	DefaultSubscriptionReload string `json:"default_subscription_reload,omitempty"`
	// DefaultSubscriptionMaxNodes — кап узлов подписки по умолчанию;
	// 0 = встроенный потолок (3000).
	DefaultSubscriptionMaxNodes int `json:"default_subscription_max_nodes,omitempty"`

	// SubscriptionUserAgent — пользовательский User-Agent для subscription
	// requests. Пустая строка / отсутствие поля → fallback на
	// configtypes.BuildSubscriptionUserAgent() (default, например
	// `LxBox/1.1.4 (desktop; macOS)`).
	//
	// Use cases:
	//   - Провайдер требует UA от конкретного клиента (`v2rayN/...`,
	//     `Hiddify/...`, `Shadowrocket/...`) и режет наш default.
	//   - Тестировать обходные конфиги без перекомпиляции лаунчера.
	//   - Облегчить fingerprint когда default UA блокируется на CDN-уровне.
	//
	// Передаётся в fetcher через SubscriptionRequestSettings.UserAgent —
	// applySubscriptionRequestHeaders использует custom если не пустой,
	// иначе BuildSubscriptionUserAgent.
	SubscriptionUserAgent string `json:"subscription_user_agent,omitempty"`
}

// ShouldSendHWID — true если флаг nil (default) или явно true.
// Используется fetcher'ом подписки чтобы решить, добавлять X-Hwid-семейство
// заголовков в request или нет.
func (s *Settings) ShouldSendHWID() bool {
	if s == nil {
		return true
	}
	return s.SubscriptionSendHWID == nil || *s.SubscriptionSendHWID
}

// ShouldElevateOnStartForTun — true если флаг nil (default) или явно true.
func (s *Settings) ShouldElevateOnStartForTun() bool {
	if s == nil {
		return true
	}
	return s.ElevateOnStartForTun == nil || *s.ElevateOnStartForTun
}

// EnsureHWID возвращает существующий HWID (если уже сгенерирован), либо
// генерирует свежий UUIDv4 и сохраняет в s.HWID. На диск новый HWID попадает,
// только если вызвать внутри UpdateSettings.
//
// UUIDv4 строится через crypto/rand (RFC 4122 §4.4): 16 random bytes,
// version=4 (bits 12-15 of time_hi_and_version), variant=10 (bits 6-7 of
// clock_seq_hi_and_reserved). Не тянем google/uuid ради 30 строк кода.
func (s *Settings) EnsureHWID() string {
	if s == nil {
		return ""
	}
	if s.HWID != "" {
		return s.HWID
	}
	s.HWID = GenerateUUIDv4()
	return s.HWID
}

// GenerateUUIDv4 generates a fresh random UUIDv4 string in canonical
// 8-4-4-4-12 hex form (lowercase). Used by Settings.EnsureHWID and the
// Settings tab "Regenerate" button.
//
// Falls back to a zero-padded fake UUID if crypto/rand fails (extremely
// unlikely on hosted platforms). Better than panic'ing inside the
// settings-load path.
func GenerateUUIDv4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		debuglog.WarnLog("locale: crypto/rand for UUIDv4 failed: %v — falling back to zero UUID", err)
		return "00000000-0000-4000-8000-000000000000"
	}
	// RFC 4122 §4.4: version=4 (bits 4-7 of byte 6), variant=10 (bits 6-7 of byte 8).
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	hexBytes := hex.EncodeToString(b[:])
	return hexBytes[0:8] + "-" + hexBytes[8:12] + "-" + hexBytes[12:16] + "-" + hexBytes[16:20] + "-" + hexBytes[20:32]
}

// MarkTemplateInstalled persists the launcher version that just installed the
// template. Called after a successful template download — see SPEC 046.
//
// Failure to persist is non-fatal for the immediate operation but logged: if
// the version isn't recorded the next launch refreshes the template once more
// (cosmetic UX nuisance, not a correctness issue).
func MarkTemplateInstalled(binDir, appVersion string) error {
	return UpdateSettings(binDir, func(s *Settings) { s.LastTemplateLauncherVersion = appVersion })
}

// MarkConfigDataRoot persists the data root config.json was just built with
// (SPEC 135 §3.5). No write when it is already recorded: rebuilds are frequent.
func MarkConfigDataRoot(binDir, root string) error {
	return UpdateSettings(binDir, func(s *Settings) { s.ConfigDataRoot = root })
}

// MarkConfigCoreVersion persists the core version config.json was just built
// for; no write when it is already recorded.
func MarkConfigCoreVersion(binDir, version string) error {
	return UpdateSettings(binDir, func(s *Settings) { s.ConfigCoreVersion = version })
}

// MarkFirstRunNoticeShown persists that the one-time "no previous data found"
// notice was shown (SPEC 135 §3.4).
func MarkFirstRunNoticeShown(binDir string) error {
	return UpdateSettings(binDir, func(s *Settings) { s.FirstRunNoticeShown = true })
}

// MarkHiddenDataNoticeShown persists that the user declined to switch to the
// data found in the system folder while portable.txt is present (SPEC 135).
func MarkHiddenDataNoticeShown(binDir string) error {
	return UpdateSettings(binDir, func(s *Settings) { s.HiddenDataNoticeShown = true })
}

// MarkDaemonUnsafeNoticeShown persists the launcher version that showed the
// "daemon service runs a user-writable binary" warning (SPEC 136 §6).
func MarkDaemonUnsafeNoticeShown(binDir, appVersion string) error {
	return UpdateSettings(binDir, func(s *Settings) { s.DaemonUnsafeNoticeVersion = appVersion })
}

// MarkStorageLeftover persists what a Portable switch left behind at the old
// place ("" clears it) into settings.json of the new place (SPEC 135 §4.2).
func MarkStorageLeftover(binDir, path string) error {
	return UpdateSettings(binDir, func(s *Settings) { s.StorageLeftover = path })
}

// MarkLocalesRefreshed persists the launcher version that just refreshed the
// locale catalogs. Not marked on download failure — the next launch retries.
func MarkLocalesRefreshed(binDir, appVersion string) error {
	return UpdateSettings(binDir, func(s *Settings) { s.LastLocaleLauncherVersion = appVersion })
}

const (
	settingsFileName = "settings.json"
	// settingsBadSuffix marks the single set-aside copy of a settings.json that
	// could not be parsed; a later one replaces it.
	settingsBadSuffix = ".bad"
	// settingsTempSuffix ends the name of a file being written.
	settingsTempSuffix = ".tmp"
	// settingsTempMaxAge — an older temp file is a leftover of a killed process.
	settingsTempMaxAge = 10 * time.Minute
)

// settingsMu serializes every access to settings.json: UpdateSettings holds it
// for the whole read-modify-write, LoadSettings for the read.
var settingsMu sync.RWMutex

// settingsReset — a damaged settings.json was set aside in this run.
var settingsReset atomic.Bool

// settingsCleaned — binDirs already cleaned of leftover temp files.
var settingsCleaned sync.Map

// errSettingsInvalid — settings.json was read but is not valid settings JSON.
var errSettingsInvalid = errors.New("invalid settings.json")

// LoadSettings reads settings from binDir/settings.json.
// Returns default settings if the file doesn't exist or can't be read; the
// latter is logged. The file itself is left alone.
//
// The result is a snapshot: to change a setting use UpdateSettings.
func LoadSettings(binDir string) Settings {
	cleanSettingsTemp(binDir)
	settingsMu.RLock()
	defer settingsMu.RUnlock()
	s, err := readSettingsFile(filepath.Join(binDir, settingsFileName))
	if err != nil {
		debuglog.WarnLog("locale: %v — using default settings", err)
	}
	return s
}

// UpdateSettings is the only way to change binDir/settings.json: it reads the
// current settings, applies mutate and writes the result, all under one lock,
// so concurrent edits of different fields never lose each other. Nothing is
// written when mutate changes nothing.
//
// mutate must only touch the struct it is given: LoadSettings, UpdateSettings
// and the Mark* helpers take the same lock and would deadlock inside it. It is
// not called at all when the file can't be read.
//
// A settings.json that doesn't parse is never overwritten: it is moved to
// settings.json.bad first and the update starts from defaults. If it can't be
// moved, or the file can't be read at all, nothing is written and the error is
// returned: an unreadable file may well hold good settings.
func UpdateSettings(binDir string, mutate func(*Settings)) error {
	cleanSettingsTemp(binDir)
	settingsMu.Lock()
	defer settingsMu.Unlock()

	path := filepath.Join(binDir, settingsFileName)
	s, readErr := readSettingsFile(path)
	if readErr != nil && !errors.Is(readErr, errSettingsInvalid) {
		return readErr
	}

	before, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("locale: marshal settings: %w", err)
	}
	mutate(&s)
	after, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("locale: marshal settings: %w", err)
	}
	if bytes.Equal(before, after) {
		return nil
	}

	if readErr != nil {
		if err := setAsideSettingsFile(path, readErr); err != nil {
			return err
		}
	}
	return writeSettingsFile(path, s)
}

// ResetDamagedSettings moves a settings.json that doesn't parse to
// settings.json.bad right away. Called at startup, so that the user learns about
// the reset now and not after some later setting is changed.
func ResetDamagedSettings(binDir string) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	path := filepath.Join(binDir, settingsFileName)
	if _, err := readSettingsFile(path); errors.Is(err, errSettingsInvalid) {
		if err := setAsideSettingsFile(path, err); err != nil {
			debuglog.WarnLog("locale: %v", err)
		}
	}
}

// SettingsWereReset reports whether a damaged settings.json was set aside in
// this run of the launcher.
func SettingsWereReset() bool { return settingsReset.Load() }

// setAsideSettingsFile moves the damaged file to .bad. Callers hold settingsMu.
func setAsideSettingsFile(path string, cause error) error {
	bad := path + settingsBadSuffix
	if err := os.Rename(path, bad); err != nil {
		return fmt.Errorf("set the damaged settings aside: %w", err)
	}
	settingsReset.Store(true)
	debuglog.WarnLog("locale: %v — kept as %s, starting from default settings", cause, bad)
	return nil
}

// cleanSettingsTemp removes temp files a killed process left next to
// settings.json; once per binDir and run.
func cleanSettingsTemp(binDir string) {
	if _, done := settingsCleaned.LoadOrStore(binDir, true); done {
		return
	}
	entries, err := os.ReadDir(binDir)
	if err != nil {
		return // no folder yet: nothing to clean
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, settingsFileName+".") || !strings.HasSuffix(name, settingsTempSuffix) {
			continue
		}
		if info, err := e.Info(); err != nil || info.IsDir() || time.Since(info.ModTime()) < settingsTempMaxAge {
			continue
		}
		if err := os.Remove(filepath.Join(binDir, name)); err != nil {
			debuglog.WarnLog("locale: remove leftover %s: %v", name, err)
		}
	}
}

// readSettingsFile returns defaults without an error when the file is absent
// (first run) or blank (nothing to keep), and defaults with an error when it exists but can't be read or
// parsed. Callers hold settingsMu.
func readSettingsFile(path string) (Settings, error) {
	def := Settings{Lang: "en"}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return def, nil
	}
	if err != nil {
		return def, fmt.Errorf("read settings: %w", err)
	}
	// Windows editors save UTF-8 with a byte order mark, JSON has none.
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(data)) == 0 {
		return def, nil
	}
	s := def
	if err := json.Unmarshal(data, &s); err != nil {
		return def, fmt.Errorf("%w: %v", errSettingsInvalid, err)
	}
	if s.Lang == "" {
		s.Lang = "en"
	}
	return s, nil
}

// writeSettingsFile replaces the file atomically: a uniquely named sibling temp
// file, then rename. Protects against a crash mid-write leaving the user with a
// zero-byte settings.json. Callers hold settingsMu.
func writeSettingsFile(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("locale: marshal settings: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*"+settingsTempSuffix)
	if err != nil {
		return fmt.Errorf("locale: create temp settings: %w", err)
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		// CreateTemp makes 0600; settings.json keeps its usual mode.
		err = os.Chmod(tmp, platform.DefaultFileMode)
	}
	if err == nil {
		err = platform.ReplaceFile(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp) // best effort: the write error is what matters
		return fmt.Errorf("locale: write settings: %w", err)
	}
	return nil
}
