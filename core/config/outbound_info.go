package config

import (
	"encoding/json"
	"fmt"
)

// OutboundInfo — what an outbound or an endpoint of config.json is.
type OutboundInfo struct {
	Type string
	// Pool — over how many servers a group spreads connections; 0 — it does not.
	Pool int
}

// OutboundsByTag — the outbounds and the endpoints of config.json.
func OutboundsByTag(configPath string) (map[string]OutboundInfo, error) {
	data, err := getConfigJSON(configPath)
	if err != nil {
		return nil, err
	}
	type record struct {
		Type      string            `json:"type"`
		Tag       string            `json:"tag"`
		Outbounds []json.RawMessage `json:"outbounds"`
		Balancer  *struct {
			Pool int `json:"pool"`
		} `json:"balancer"`
	}
	var cfg struct {
		Outbounds []record `json:"outbounds"`
		Endpoints []record `json:"endpoints"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	out := make(map[string]OutboundInfo, len(cfg.Outbounds)+len(cfg.Endpoints))
	for _, r := range append(cfg.Outbounds, cfg.Endpoints...) {
		info := OutboundInfo{Type: r.Type}
		if r.Balancer != nil { // a pool is not larger than the group; 0 — all of it
			info.Pool = r.Balancer.Pool
			if info.Pool <= 0 || info.Pool > len(r.Outbounds) {
				info.Pool = len(r.Outbounds)
			}
		}
		out[r.Tag] = info
	}
	return out, nil
}
