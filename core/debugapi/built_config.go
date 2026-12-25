// File built_config.go — что из настроек дошло до собранного конфига: чтение
// последнего config.json этого компьютера или машины. «Не знаю» отдаётся
// как null, а не нулём: AI-помощница принимала ноль за ответ.
package debugapi

import (
	"errors"
	"os"
	"time"

	"singbox-launcher/api"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/debuglog"
)

// sameSave — настройки, записанные вместе с конфигом, не новее его: выключенный
// ядром узел сборка сохраняет сразу после замены файла.
const sameSave = 2 * time.Second

// builtConfigOf читает собранный конфиг один раз на запрос.
func (s *Server) builtConfigOf(acc stateAccess, st *state.State) (stateedit.BuiltConfig, map[string][]string) {
	var out stateedit.BuiltConfig
	tags, err := config.ReadBuiltTags(acc.configPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			debuglog.WarnLog("debugapi: built config: %v", err)
		}
		return out, nil
	}
	out.Tags = tags.Tags
	out.Dropped, out.Reported = config.DroppedNodesFor(acc.owner)
	out.Stale = s.configStale(acc, st, out.Reported)
	return out, tags.Groups
}

// configStale — новее ли настройки собранного конфига; nil — неизвестно.
// built — конфиг собирали в этом запуске лаунчера.
func (s *Server) configStale(acc stateAccess, st *state.State, built bool) *bool {
	yes, no := true, false
	if acc.local && s.facade.ConfigStale() {
		return &yes
	}
	cfg, err := os.Stat(acc.configPath)
	if err != nil {
		return nil
	}
	saved, err := os.Stat(acc.path)
	if err != nil {
		return nil
	}
	if !saved.ModTime().After(cfg.ModTime().Add(sameSave)) || acc.local && built {
		// Отметку «устарело» у этого компьютера ставит каждая правка; без неё
		// файл новее только из-за записи об обновлении подписки.
		return &no
	}
	if acc.local || lastFetch(st).After(cfg.ModTime()) {
		// После перезапуска лаунчера отметки нет, а у машины её не бывает:
		// последней могла быть запись о загрузке подписки, а не правка.
		return nil
	}
	return &yes
}

// lastFetch — последняя попытка загрузить подписку.
func lastFetch(st *state.State) time.Time {
	var last time.Time
	for _, src := range st.GetSubscriptionSources() {
		if src.UpdateStatus == nil {
			continue
		}
		if at, err := time.Parse(time.RFC3339, src.UpdateStatus.LastAttemptAt); err == nil && at.After(last) {
			last = at
		}
	}
	return last
}

// nodeStates — узлы состояния с их местом в конфиге.
func (s *Server) nodeStates(acc stateAccess, st *state.State) ([]stateedit.NodeState, *bool) {
	built, _ := s.builtConfigOf(acc, st)
	var system []string
	if td := s.editTemplate(); td != nil {
		system = td.SystemOutboundTags()
	}
	return stateedit.NodeStates(st, system, built), built.Stale
}

// Источник сведений о выходах.
const (
	exitsFromCore   = "core"
	exitsFromConfig = "config"
)

// exitsSource — состав групп: у работающего ядра, а без его ответа — из
// последнего собранного конфига.
type exitsSource struct {
	lookup groupLookup // nil — ядро не работает
	groups map[string][]string
}

type directionExits struct {
	// ExitCount — nil: неизвестно.
	ExitCount *int `json:"exit_count"`
	// ExitsFrom — core, config или "" (неизвестно).
	ExitsFrom string `json:"exits_from"`
}

func (e exitsSource) of(tag string) (names []string, current string, out directionExits) {
	if e.lookup != nil {
		if list, exit, err := exitOf(e.lookup, tag); err == nil {
			n := len(list)
			return proxyNames(list), exit, directionExits{&n, exitsFromCore}
		}
	}
	if list, ok := e.groups[tag]; ok {
		n := len(list)
		return list, "", directionExits{&n, exitsFromConfig}
	}
	return nil, "", directionExits{}
}

func proxyNames(list []api.ProxyInfo) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		out = append(out, p.Name)
	}
	return out
}

// Потолок имён выходов: в списке Направлений и у одного Направления.
const (
	listedExits    = 50
	listedExitsOne = 1000
)

type directionRow struct {
	stateedit.DirectionView
	directionExits
	// Exits — имена из конфига, не больше потолка; всего их exit_count.
	Exits []string `json:"exits"`
}

func (e exitsSource) row(v stateedit.DirectionView, limit int) directionRow {
	names, _, exits := e.of(v.Tag)
	if len(names) > limit {
		names = names[:limit]
	}
	return directionRow{v, exits, names}
}
