package business

import (
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
)

// SourcePreview — что даст вставка текста: для окна подтверждения ссылки.
type SourcePreview struct {
	Subscriptions []string // адреса
	Nodes         []string // «имя — тип, адрес:порт»
}

// PreviewSources разбирает текст тем же разбором, что и Add, ничего не
// добавляя.
func PreviewSources(input string) (SourcePreview, error) {
	parsed, err := parseSourceInput(strings.TrimSpace(input), 0)
	if err != nil {
		return SourcePreview{}, err
	}
	p := SourcePreview{Subscriptions: parsed.Subscriptions}
	for _, n := range parsed.Nodes {
		p.Nodes = append(p.Nodes, nodePreviewLine(n.Tag, n.Body))
	}
	for _, c := range parsed.Containers {
		if c.URL != "" {
			p.Subscriptions = append(p.Subscriptions, c.URL)
		}
		if len(c.Nodes) == 0 && c.URL == "" {
			p.Nodes = append(p.Nodes, c.NodeTagOrLabel())
		}
		for _, n := range c.Nodes {
			p.Nodes = append(p.Nodes, nodePreviewLine(n.Tag, n.Body))
		}
	}
	if len(p.Subscriptions)+len(p.Nodes) == 0 && len(parsed.Skipped) > 0 {
		return SourcePreview{}, errors.New(SkippedText(parsed.Skipped))
	}
	return p, nil
}

func nodePreviewLine(tag string, body json.RawMessage) string {
	var b struct {
		Type       string `json:"type"`
		Server     string `json:"server"`
		ServerPort int    `json:"server_port"`
		Peers      []struct {
			Address string `json:"address"`
			Port    int    `json:"port"`
		} `json:"peers"`
	}
	if json.Unmarshal(body, &b) != nil {
		return tag
	}
	if b.Server == "" && len(b.Peers) > 0 {
		b.Server, b.ServerPort = b.Peers[0].Address, b.Peers[0].Port
	}
	line := tag
	if b.Type != "" {
		line += " — " + b.Type
	}
	if b.Server != "" {
		addr := b.Server
		if b.ServerPort > 0 {
			addr = net.JoinHostPort(b.Server, strconv.Itoa(b.ServerPort))
		}
		line += ", " + addr
	}
	return line
}
