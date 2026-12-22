// File openconnect_certfix.go — кнопки решения ошибки сертификата узла
// OpenConnect (SPEC 196 §3–§4): правка `tls` узла в состоянии цели и
// применение тем же путём, что у остальных правок.
//
// Этот компьютер: state.json + dirty-маркеры, ядро работает — перезапуск с
// пересборкой (как Rebuild & restart). Удалённая машина: файл состояния
// машины под MachineStateLock, пересборка MachineConfigRebuildFunc и
// доставка RemoteRegistry.Deploy — цепочка авто-деплоя (SPEC 164).
package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// OpenConnectTLSFix — что кнопка пишет в `tls` узла. Заполнено одно поле.
type OpenConnectTLSFix struct {
	// TrustPEM — PEM сертификата строками: добавляется в
	// tls.certificate_authority (повтор не дублируется).
	TrustPEM []string
	// Pin — pin-sha256 листа: tls.peer_fingerprint = [Pin], insecure снят.
	Pin string
	// Insecure — tls.insecure = true.
	Insecure bool
	// ServerName — tls.server_name.
	ServerName string
}

// Отказы поиска узла: UI показывает вместо кнопок строку.
var (
	ErrCertFixNodeNotFound     = errors.New("node is not found in the saved configuration")
	ErrCertFixNodeSubscription = errors.New("node comes from a subscription")
	ErrCertFixCAPath           = errors.New("node uses tls.certificate_authority_path")
)

// certFixStatePath — файл состояния цели и мьютекс записи.
func (ac *AppController) certFixStatePath(t CoreTarget) (string, func(), error) {
	if ac == nil || ac.FileService == nil {
		return "", nil, errors.New("launcher is not initialized")
	}
	data := ac.FileService.Layout.Data
	if t.Scope == services.ScopeRemote {
		if t.MachineID == "" {
			return "", nil, errors.New("no machine selected")
		}
		mu := ac.MachineStateLock(t.MachineID)
		mu.Lock()
		return platform.GetWizardStatePathFor(data, constants.ConfigTargetRemote, t.MachineID), mu.Unlock, nil
	}
	ac.SubscriptionMu.Lock()
	return platform.GetWizardStatePath(data), ac.SubscriptionMu.Unlock, nil
}

// findCertFixNode — узел по тегу: свой сервер в корне или член папки с тем
// же сырым тегом. Узел подписки не правится — подписка его перезапишет.
func findCertFixNode(st *state.State, tag string) (*state.Node, error) {
	var found *state.Node
	fromSub := false
	for i := range st.Sources {
		src := &st.Sources[i]
		switch src.Kind {
		case state.SourceKindServer:
			if src.Tag == tag && found == nil {
				found = &src.Node
			}
		case state.SourceKindFolder, state.SourceKindSubscription:
			for j := range src.Nodes {
				if src.Nodes[j].Tag != tag {
					continue
				}
				if src.Kind == state.SourceKindSubscription {
					fromSub = true
				} else if found == nil {
					found = &src.Nodes[j]
				}
			}
		}
	}
	if found != nil {
		return found, nil
	}
	if fromSub {
		return nil, ErrCertFixNodeSubscription
	}
	return nil, ErrCertFixNodeNotFound
}

// OpenConnectCertFixCheck — можно ли править узел кнопками (без записи).
// nil — можно; иначе одна из ErrCertFix*.
func (ac *AppController) OpenConnectCertFixCheck(t CoreTarget, tag string) error {
	t = ac.OpenConnectTargetOf(t)
	path, unlock, err := ac.certFixStatePath(t)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := state.Load(path)
	if err != nil {
		return err
	}
	node, err := findCertFixNode(st, tag)
	if err != nil {
		return err
	}
	ob, err := bodyMap(node.Body)
	if err != nil {
		return err
	}
	if tls, _ := ob["tls"].(map[string]interface{}); tls != nil {
		if p, _ := tls["certificate_authority_path"].(string); strings.TrimSpace(p) != "" {
			return ErrCertFixCAPath
		}
	}
	return nil
}

// ApplyOpenConnectTLSFix пишет fix в узел и применяет. Блокирующий (сеть у
// удалённой машины) — звать из горутины.
func (ac *AppController) ApplyOpenConnectTLSFix(t CoreTarget, tag string, fix OpenConnectTLSFix) error {
	t = ac.OpenConnectTargetOf(t)
	path, unlock, err := ac.certFixStatePath(t)
	if err != nil {
		return err
	}
	if err := state.CheckSchemaCompatible(path); err != nil && !errors.Is(err, state.ErrSchemaFileMissing) {
		unlock()
		return err
	}
	st, err := state.Load(path)
	if err != nil {
		unlock()
		return err
	}
	node, err := findCertFixNode(st, tag)
	if err != nil {
		unlock()
		return err
	}
	if err := applyTLSFixToNode(node, fix); err != nil {
		unlock()
		return err
	}
	err = st.Save(path)
	unlock()
	if err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	debuglog.InfoLog("openconnect: certificate fix written to node (scope %v)", t.Scope)
	if t.Scope == services.ScopeRemote {
		ac.publishCertFixStateChanged(constants.ConfigTargetRemote, t.MachineID)
		return ac.redeployMachine(t.MachineID)
	}
	if ac.StateService != nil {
		ac.StateService.MarkCacheStale()
		ac.StateService.MarkConfigStale()
	}
	ac.publishCertFixStateChanged(constants.ConfigTargetLocal, "")
	if ac.RunningState != nil && ac.RunningState.IsRunning() {
		KillSingBoxForRestart()
		return nil
	}
	return ignoreConfigRejected(ac.RebuildConfigIfDirty())
}

func (ac *AppController) publishCertFixStateChanged(target, machineID string) {
	if ac.EventBus == nil {
		return
	}
	ac.EventBus.Publish(events.Event{
		Kind: events.StateChanged,
		Payload: events.StateChangedPayload{
			Changed: []string{"sources"}, Source: events.StateSourceNodeFix,
			Target: target, MachineID: machineID,
		},
	})
}

// redeployMachine — пересборка и доставка конфига машины (шаги 4 и 7
// авто-деплоя).
func (ac *AppController) redeployMachine(id string) error {
	if ac.MachineConfigRebuildFunc == nil {
		return errors.New("config builder is not available")
	}
	if _, err := ac.MachineConfigRebuildFunc(id); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if _, err := services.NewRemoteRegistry(ac.FileService.Layout.Data).Deploy(id, nil); err != nil {
		return fmt.Errorf("deploy: %w", err)
	}
	return nil
}

func bodyMap(body json.RawMessage) (map[string]interface{}, error) {
	ob := map[string]interface{}{}
	if len(body) == 0 {
		return ob, nil
	}
	if err := json.Unmarshal(body, &ob); err != nil {
		return nil, fmt.Errorf("node body: %w", err)
	}
	return ob, nil
}

// applyTLSFixToNode — правка тела; у узла с источником singbox источник
// переписывается тем же телом (как форма, SPEC 167).
func applyTLSFixToNode(node *state.Node, fix OpenConnectTLSFix) error {
	ob, err := bodyMap(node.Body)
	if err != nil {
		return err
	}
	tls, _ := ob["tls"].(map[string]interface{})
	if tls == nil {
		tls = map[string]interface{}{}
	}
	switch {
	case len(fix.TrustPEM) > 0:
		if p, _ := tls["certificate_authority_path"].(string); strings.TrimSpace(p) != "" {
			return ErrCertFixCAPath
		}
		tls["certificate_authority"] = appendPEM(tls["certificate_authority"], fix.TrustPEM)
	case fix.Pin != "":
		tls["peer_fingerprint"] = []interface{}{fix.Pin}
		delete(tls, "insecure")
	case fix.Insecure:
		tls["insecure"] = true
	case fix.ServerName != "":
		tls["server_name"] = fix.ServerName
	default:
		return errors.New("nothing to change")
	}
	ob["tls"] = tls
	body, err := json.Marshal(ob)
	if err != nil {
		return err
	}
	before := node.Body
	node.Body = body
	node.RevalidateCoreVerdictAfterBodyChange(before)
	if node.Origin != nil && node.Origin.Kind == state.OriginKindSingbox {
		node.Origin.Raw = string(body)
	}
	return nil
}

// appendPEM — строки PEM к имеющемуся listable-значению (строка или
// список); тот же сертификат второй раз не добавляется.
func appendPEM(cur interface{}, add []string) []interface{} {
	var out []interface{}
	switch v := cur.(type) {
	case string:
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	case []interface{}:
		out = append(out, v...)
	}
	joined := make([]string, 0, len(out))
	for _, x := range out {
		if s, ok := x.(string); ok {
			joined = append(joined, s)
		}
	}
	if strings.Contains(strings.Join(joined, "\n"), strings.Join(add, "\n")) {
		return out
	}
	for _, s := range add {
		out = append(out, s)
	}
	return out
}
