// File tailscale_state.go — каталоги состояния tailscale под демоном
// (`GET`/`DELETE /admin/tailscale-state`, SPEC 176 ядра, lx.50).
//
// Под демоном каталоги `<state_dir>/tailscale/<имя>` создаёт процесс демона
// (root, SYSTEM), и лаунчер не может их удалить сам. Решение «какой каталог
// лишний» остаётся у лаунчера, демон только следит за границами корня и не
// даёт удалить каталог endpoint'а активного или last-good конфига (409).
package lxdclient

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// TailscaleStateDir — каталог под корнем демона.
type TailscaleStateDir struct {
	Name   string   `json:"name"`
	InUse  bool     `json:"in_use"`
	UsedBy []string `json:"used_by,omitempty"`
}

// TailscaleStateList — ответ GET /admin/tailscale-state.
type TailscaleStateList struct {
	Root        string              `json:"root"`
	Directories []TailscaleStateDir `json:"directories"`
}

// TailscaleStateError — отказ демона. 404 у демона без маршрута (ядро старше
// lx.50) и у отсутствующего каталога неразличимы по коду: вызывающий
// трактует оба как «удалять нечего».
type TailscaleStateError struct {
	StatusCode int
	Name       string
	Message    string
}

func (e *TailscaleStateError) Error() string {
	if e.Name == "" {
		return fmt.Sprintf("tailscale state: HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("tailscale state %q: HTTP %d: %s", e.Name, e.StatusCode, e.Message)
}

// InUse — каталог занят endpoint'ом активного или last-good конфига.
func (e *TailscaleStateError) InUse() bool { return e.StatusCode == http.StatusConflict }

// NotFound — нет каталога, нет корня или демон не знает маршрута.
func (e *TailscaleStateError) NotFound() bool { return e.StatusCode == http.StatusNotFound }

// TailscaleStates — список каталогов под `<state_dir>/tailscale`.
func (c *Client) TailscaleStates() (TailscaleStateList, error) {
	resp, err := c.do(http.MethodGet, "/admin/tailscale-state", nil, "")
	if err != nil {
		return TailscaleStateList{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return TailscaleStateList{}, &TailscaleStateError{StatusCode: resp.StatusCode, Message: decodeError(resp)}
	}
	var out TailscaleStateList
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return TailscaleStateList{}, fmt.Errorf("lxdclient: tailscale state: parse: %w", err)
	}
	return out, nil
}

// DeleteTailscaleState удаляет каталог `<state_dir>/tailscale/<name>`.
func (c *Client) DeleteTailscaleState(name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("lxdclient: tailscale state name is empty")
	}
	resp, err := c.do(http.MethodDelete, "/admin/tailscale-state/"+url.PathEscape(name), nil, "")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return &TailscaleStateError{StatusCode: resp.StatusCode, Name: name, Message: decodeError(resp)}
	}
	return nil
}

// DeleteTailscaleStateByTag удаляет каталог узла по его тегу
// (`DELETE /admin/tailscale-state?tag=`, lx.51): каталог демон находит сам —
// по своей записи «тег → каталог», без неё по имени из тега.
func (c *Client) DeleteTailscaleStateByTag(tag string) error {
	if strings.TrimSpace(tag) == "" {
		return fmt.Errorf("lxdclient: tailscale state tag is empty")
	}
	resp, err := c.do(http.MethodDelete, "/admin/tailscale-state?tag="+url.QueryEscape(tag), nil, "")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return &TailscaleStateError{StatusCode: resp.StatusCode, Name: tag, Message: decodeError(resp)}
	}
	return nil
}

// TailscaleStateTouch — ответ POST /admin/tailscale-state/touch.
type TailscaleStateTouch struct {
	Touched map[string]string `json:"touched"`
	Missing []string          `json:"missing"`
}

// TouchTailscaleState продлевает срок автоуборки каталогов узлов, которых нет
// в конфиге (выключенных): без продления демон удалит их через неделю своей
// работы (SPEC 176 ядра, lx.51).
func (c *Client) TouchTailscaleState(tags []string) (TailscaleStateTouch, error) {
	body, err := json.Marshal(map[string][]string{"tags": tags})
	if err != nil {
		return TailscaleStateTouch{}, err
	}
	resp, err := c.do(http.MethodPost, "/admin/tailscale-state/touch", bytes.NewReader(body), "application/json")
	if err != nil {
		return TailscaleStateTouch{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return TailscaleStateTouch{}, &TailscaleStateError{StatusCode: resp.StatusCode, Message: decodeError(resp)}
	}
	var out TailscaleStateTouch
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&out); err != nil {
		return TailscaleStateTouch{}, fmt.Errorf("lxdclient: tailscale state touch: parse: %w", err)
	}
	return out, nil
}
