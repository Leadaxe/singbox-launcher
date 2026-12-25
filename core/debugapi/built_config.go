// File built_config.go — что из настроек дошло до собранного конфига: чтение
// последнего config.json этого компьютера или машины. «Не знаю» отдаётся
// как null, а не нулём: AI-помощница принимала ноль за ответ.
package debugapi

import (
	"errors"
	"os"

	"singbox-launcher/api"
	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/locale"
)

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
	out.Stale = s.configStale(acc, st)
	return out, tags.Groups
}

// configStale — новее ли настройки собранного конфига; nil — конфига нет.
// Ответ не зависит от перезапуска лаунчера: сверяется запись о сборке.
func (s *Server) configStale(acc stateAccess, st *state.State) *bool {
	if !acc.local {
		stale, known := s.remote.Registry.ConfigStale(acc.owner, st)
		if !known {
			return nil
		}
		return &stale
	}
	if _, err := os.Stat(acc.configPath); err != nil {
		return nil
	}
	// Отметка раньше отпечатка: конфиг устаревает и без правки настроек.
	stale := s.facade.ConfigStale() ||
		state.BuiltFromOther(state.SettingsPrint(st), locale.LoadSettings(s.facade.GetLayout().Data.Bin()).ConfigStatePrint)
	return &stale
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
