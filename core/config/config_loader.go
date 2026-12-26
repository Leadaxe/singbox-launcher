package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/config/registry"
)

// GetSelectorGroupsFromConfig extracts selector group names from config.json
func GetSelectorGroupsFromConfig(configPath string) ([]string, string, error) {
	cleanData, err := getConfigJSON(configPath)
	if err != nil {
		return nil, "", err
	}
	var jsonData map[string]interface{}
	if err := json.Unmarshal(cleanData, &jsonData); err != nil {
		return nil, "", fmt.Errorf("failed to parse JSON: %w", err)
	}

	// Extract selector groups from outbounds
	outbounds, ok := jsonData["outbounds"].([]interface{})
	if !ok {
		return []string{"proxy-out"}, "", nil
	}

	var selectorGroups []string
	var defaultSelector string

	// Get default from route.final
	if route, ok := jsonData["route"].(map[string]interface{}); ok {
		if final, ok := route["final"].(string); ok {
			defaultSelector = final
		}
	}

	// Find all selector type outbounds
	for _, outbound := range outbounds {
		outboundMap, ok := outbound.(map[string]interface{})
		if !ok {
			continue
		}

		outboundType, _ := outboundMap["type"].(string)
		if outboundType == "selector" {
			if tag, ok := outboundMap["tag"].(string); ok {
				// Skip if already in list
				found := false
				for _, existing := range selectorGroups {
					if existing == tag {
						found = true
						break
					}
				}
				if !found {
					selectorGroups = append(selectorGroups, tag)
				}
			}
		}
	}

	// If no selectors found, return default
	if len(selectorGroups) == 0 {
		selectorGroups = []string{"proxy-out"}
	}

	// If defaultSelector is not in the list, use first one
	if defaultSelector != "" {
		found := false
		for _, group := range selectorGroups {
			if group == defaultSelector {
				found = true
				break
			}
		}
		if !found {
			defaultSelector = selectorGroups[0]
		}
	} else {
		defaultSelector = selectorGroups[0]
	}

	return selectorGroups, defaultSelector, nil
}

// getConfigJSON reads config and returns JSON safe to parse (JSONC).
func getConfigJSON(configPath string) ([]byte, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config: %w", err)
	}
	return jsonc.ToJSON(data), nil
}

// BuiltTags — что есть в собранном конфиге: теги всех outbounds и endpoints и
// состав групп (selector, urltest).
type BuiltTags struct {
	Tags   map[string]bool
	Groups map[string][]string
}

// ReadBuiltTags читает собранный конфиг один раз на весь ответ: у человека
// бывают тысячи узлов. Файла нет — ошибка os.ErrNotExist.
func ReadBuiltTags(configPath string) (*BuiltTags, error) {
	data, err := getConfigJSON(configPath)
	if err != nil {
		return nil, err
	}
	type entry struct {
		Tag       string          `json:"tag"`
		Type      string          `json:"type"`
		Outbounds json.RawMessage `json:"outbounds"`
	}
	var doc struct {
		Outbounds []entry `json:"outbounds"`
		Endpoints []entry `json:"endpoints"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	out := &BuiltTags{Tags: map[string]bool{}, Groups: map[string][]string{}}
	for _, e := range append(doc.Outbounds, doc.Endpoints...) {
		if e.Tag == "" {
			continue
		}
		out.Tags[e.Tag] = true
		if e.Type == "selector" || e.Type == "urltest" {
			members := []string{}
			if err := json.Unmarshal(e.Outbounds, &members); err != nil && len(e.Outbounds) > 0 {
				continue // состав не прочитан — не «ноль выходов»
			}
			out.Groups[e.Tag] = members
		}
	}
	return out, nil
}

// ConfigHasTun returns true if config has any TUN inbound (used to decide if privilege escalation is needed on macOS).
func ConfigHasTun(configPath string) (bool, error) {
	cleanData, err := getConfigJSON(configPath)
	if err != nil {
		return false, err
	}
	var config map[string]interface{}
	if err := json.Unmarshal(cleanData, &config); err != nil {
		return false, fmt.Errorf("failed to parse config: %w", err)
	}
	inbounds, ok := config["inbounds"].([]interface{})
	if !ok {
		return false, nil
	}
	for _, inbound := range inbounds {
		inboundMap, ok := inbound.(map[string]interface{})
		if !ok {
			continue
		}
		if inboundMap["type"] == "tun" {
			return true, nil
		}
	}
	return false, nil
}

// TunTakesTraffic — the config has a TUN that takes the traffic of all programs:
// without auto_route it only stands ready.
func TunTakesTraffic(configPath string) (bool, error) {
	data, err := getConfigJSON(configPath)
	if err != nil {
		return false, err
	}
	var config struct {
		Inbounds []struct {
			Type      string `json:"type"`
			AutoRoute bool   `json:"auto_route"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return false, fmt.Errorf("failed to parse config: %w", err)
	}
	for _, in := range config.Inbounds {
		if in.Type == "tun" && in.AutoRoute {
			return true, nil
		}
	}
	return false, nil
}

// OutboundTypes — the type of every outbound and endpoint of the config by its tag.
func OutboundTypes(configPath string) (map[string]string, error) {
	data, err := getConfigJSON(configPath)
	if err != nil {
		return nil, err
	}
	type entry struct {
		Tag  string `json:"tag"`
		Type string `json:"type"`
	}
	var cfg struct {
		Outbounds []entry `json:"outbounds"`
		Endpoints []entry `json:"endpoints"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	out := make(map[string]string, len(cfg.Outbounds)+len(cfg.Endpoints))
	for _, e := range append(cfg.Outbounds, cfg.Endpoints...) {
		out[e.Tag] = e.Type
	}
	return out, nil
}

// LocalHTTPProxy — the address of the local proxy of the core (a mixed or http
// inbound) with its user, for the programs of this computer; nil — there is none.
// The one set as the system proxy comes first. An inbound with TLS is skipped.
func LocalHTTPProxy(configPath string) (*url.URL, error) {
	data, err := getConfigJSON(configPath)
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Inbounds []struct {
			Type   string `json:"type"`
			Listen string `json:"listen"`
			Port   int    `json:"listen_port"`
			System bool   `json:"set_system_proxy"`
			Users  []struct {
				Username string `json:"username"`
				Password string `json:"password"`
			} `json:"users"`
			TLS *struct {
				Enabled bool `json:"enabled"`
			} `json:"tls"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	var found *url.URL
	for _, in := range cfg.Inbounds {
		if in.Type != "mixed" && in.Type != "http" || in.Port <= 0 || in.TLS != nil && in.TLS.Enabled {
			continue
		}
		if found != nil && !in.System {
			continue
		}
		host := in.Listen
		if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
			host = "127.0.0.1"
		}
		found = &url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(in.Port))}
		if len(in.Users) > 0 {
			found.User = url.UserPassword(in.Users[0].Username, in.Users[0].Password)
		}
		if in.System {
			break
		}
	}
	return found, nil
}

// TunInterfaceNames returns tun.interface_name of every TUN inbound in the
// config — the exact names the core gives to ITS OWN tunnel devices.
//
// SPEC 113-F: netiface needs this to tell our own TUN apart from a foreign
// one. A system WireGuard/AmneziaWG tunnel is a legal uplink for
// bind_interface, so the name prefix ("tun", "wg") cannot decide: our
// singbox-tun0 and someone else's tun0 both match it. Only the exact name from
// the config separates them.
//
// An inbound without interface_name contributes nothing: the core then picks
// the name itself (utunN on macOS), and there is no name to compare against —
// that case is left to the own-TUN subnet check.
func TunInterfaceNames(configPath string) ([]string, error) {
	cleanData, err := getConfigJSON(configPath)
	if err != nil {
		return nil, err
	}
	var config struct {
		Inbounds []struct {
			Type          string `json:"type"`
			InterfaceName string `json:"interface_name"`
		} `json:"inbounds"`
	}
	if err := json.Unmarshal(cleanData, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	var names []string
	for _, in := range config.Inbounds {
		if in.Type != "tun" {
			continue
		}
		if n := strings.TrimSpace(in.InterfaceName); n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

// ExperimentalCacheFileFromSection parses experimental.cache_file from the JSON value of the top-level
// "experimental" key (not the full config). Returns whether removal should be attempted and the path string
// from JSON (may be relative to the sing-box working directory, typically bin/).
func ExperimentalCacheFileFromSection(raw json.RawMessage) (shouldRemove bool, path string) {
	var exp struct {
		CacheFile *struct {
			Enabled *bool  `json:"enabled"`
			Path    string `json:"path"`
		} `json:"cache_file"`
	}
	if err := json.Unmarshal(raw, &exp); err != nil || exp.CacheFile == nil {
		return false, ""
	}
	path = strings.TrimSpace(exp.CacheFile.Path)
	if path == "" {
		return false, ""
	}
	if exp.CacheFile.Enabled != nil && !*exp.CacheFile.Enabled {
		return false, ""
	}
	return true, path
}

// NetworksDirectionName — название псевдо-направления NETWORKS (SPEC 148,
// LxBox §579). Не переводится; в конфиг и в состояние не пишется.
const NetworksDirectionName = "NETWORKS"

// NetworksNodeTags — узлы псевдо-направления NETWORKS в собранном конфиге:
// запись в `endpoints[]`, тип `tailscale`, реестр не считает узел выходом
// (`exit_capable_when` ложно — в теле нет `exit_node`). Порядок — как в
// конфиге. Пустой итог означает, что NETWORKS нет.
func NetworksNodeTags(cfg map[string]interface{}) []string {
	endpoints, _ := cfg["endpoints"].([]interface{})
	var out []string
	for _, e := range endpoints {
		body, ok := e.(map[string]interface{})
		if !ok {
			continue
		}
		typ, _ := body["type"].(string)
		tag, _ := body["tag"].(string)
		if typ != "tailscale" || tag == "" {
			continue
		}
		// Реестр не прочитался — сборка считает узел выходом
		// (ParsedNode.IsExitCapable), и NETWORKS обязано судить так же.
		if reg, err := registry.Get(); err != nil || reg.ExitCapable(typ, body) {
			continue
		}
		out = append(out, tag)
	}
	return out
}

// GetNetworksNodeTagsFromConfig — NetworksNodeTags по файлу config.json.
func GetNetworksNodeTagsFromConfig(configPath string) ([]string, error) {
	cleanData, err := getConfigJSON(configPath)
	if err != nil {
		return nil, err
	}
	var jsonData map[string]interface{}
	if err := json.Unmarshal(cleanData, &jsonData); err != nil {
		return nil, fmt.Errorf("failed to parse JSON: %w", err)
	}
	return NetworksNodeTags(jsonData), nil
}
