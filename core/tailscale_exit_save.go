// File tailscale_exit_save.go — кнопка Save choice вкладки Network (SPEC 148
// §3, LxBox §581 раздел 5): действующий exit node пишется в `exit_node`
// тела узла в профиле той области, чьё ядро на экране (Local или удалённая
// машина), конфиг пересобирается. Меняется только это поле.
//
// Писать можно только в СВОЙ узел: свободный сервер в корне или член папки.
// У узла подписки тело принадлежит провайдеру, и правка потерялась бы при
// следующем обновлении — кнопка там скрыта (CanSaveTailscaleExitNode).
package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/events"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

// tailscaleExitNodeField — поле тела узла tailscale с выходом.
const tailscaleExitNodeField = "exit_node"

// errNoOwnTailscaleNode — узла с таким финальным тегом среди своих нет.
var errNoOwnTailscaleNode = errors.New("the node is not a server of your own: the choice cannot be saved")

// SetBodyTopLevelString ставит строковое поле верхнего уровня JSON-объекта,
// сохраняя порядок остальных ключей; пустое value убирает поле. Новое поле
// дописывается в конец. Результат компактный.
func SetBodyTopLevelString(body []byte, key, value string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("node body is not a JSON object")
	}
	var buf bytes.Buffer
	buf.WriteByte('{')
	first := true
	put := func(k string, v []byte) error {
		kb, err := json.Marshal(k)
		if err != nil {
			return err
		}
		if !first {
			buf.WriteByte(',')
		}
		first = false
		buf.Write(kb)
		buf.WriteByte(':')
		buf.Write(v)
		return nil
	}
	valueJSON, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	replaced := false
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, _ := kt.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		if k == key {
			replaced = true
			if value == "" {
				continue
			}
			raw = valueJSON
		}
		if err := put(k, raw); err != nil {
			return nil, err
		}
	}
	if !replaced && value != "" {
		if err := put(key, valueJSON); err != nil {
			return nil, err
		}
	}
	buf.WriteByte('}')
	var out bytes.Buffer
	if err := json.Compact(&out, buf.Bytes()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// findOwnTailscaleNode — свой узел tailscale с финальным тегом finalTag. Узел
// подписки, которому сборка отдала этот тег, своим не считается.
func findOwnTailscaleNode(s *state.State, finalTag string) *state.Node {
	src, node := findNodeByFinalTag(s, finalTag)
	if node == nil || src.Kind == state.SourceKindSubscription || !isTailscaleServer(node) {
		return nil
	}
	return node
}

// ownTailscaleNode — свой узел tailnet профиля и его финальный тег.
type ownTailscaleNode struct {
	tag  string
	node *state.Node
}

// ownTailscaleNodes — свои узлы tailnet профиля под тегами, которые им дала
// сборка: корневые и члены папок, у узла подписки записи нет. Узел выключенного
// источника тоже входит (источник могли выключить после запуска ядра), если его
// тег не достался другому.
func ownTailscaleNodes(s *state.State) []ownTailscaleNode {
	if s == nil {
		return nil
	}
	var out []ownTailscaleNode
	taken := map[string]bool{}
	add := func(t config.FinalNodeTag) {
		src, n := nodeAt(s, t)
		if n != nil && src.Kind != state.SourceKindSubscription && isTailscaleServer(n) {
			out = append(out, ownTailscaleNode{tag: t.Tag, node: n})
		}
	}
	for _, t := range finalNodeTags(s, false) {
		taken[t.Tag] = true
		add(t)
	}
	for _, t := range finalNodeTags(s, true) {
		if !s.Sources[t.Source].Enabled && !taken[t.Tag] {
			add(t)
		}
	}
	return out
}

// isTailscaleServer — сервер с телом типа tailscale.
func isTailscaleServer(n *state.Node) bool {
	if n.Kind != state.SourceKindServer || len(n.Body) == 0 {
		return false
	}
	var head struct {
		Type string `json:"type"`
	}
	return json.Unmarshal(n.Body, &head) == nil && head.Type == "tailscale"
}

// tailscaleExitStatePath — state.json профиля, в чей узел пишется выбор:
// machineID "" — профиль Local, иначе профиль удалённой машины
// (wizard_states/remote/<id>/state.json). Конфиг каждой машины строится из
// её собственного состояния, поэтому выбор, сделанный на её ядре, обязан лечь
// туда, а не в профиль Local.
func tailscaleExitStatePath(d paths.DataDir, machineID string) string {
	if id := strings.TrimSpace(machineID); id != "" {
		return platform.GetWizardStatePathFor(d, constants.ConfigTargetRemote, id)
	}
	return platform.GetWizardStatePath(d)
}

// CanSaveTailscaleExitNode — показывать ли Save choice: узел свой в профиле
// области (machineID "" — Local, иначе удалённая машина).
func (ac *AppController) CanSaveTailscaleExitNode(machineID, finalTag string) bool {
	if ac == nil || ac.FileService == nil {
		return false
	}
	s, err := state.Load(tailscaleExitStatePath(ac.FileService.Layout.Data, machineID))
	if err != nil {
		return false
	}
	return findOwnTailscaleNode(s, finalTag) != nil
}

// SaveTailscaleExitNode — Save choice панели Local: запись в свой узел
// профиля Local, затем MarkConfigStale и пересборка bin/config.json.
func (ac *AppController) SaveTailscaleExitNode(finalTag, value string) error {
	if ac == nil || ac.FileService == nil {
		return fmt.Errorf("FileService not initialized")
	}
	if err := WriteTailscaleExitNodeChoice(ac.FileService.Layout.Data, "", finalTag, value); err != nil {
		return err
	}
	if ac.StateService != nil {
		ac.StateService.MarkConfigStale()
	}
	ac.publishStateWritten(events.StateSourceAppSetting, []string{"sources"}, constants.ConfigTargetLocal, "")
	return ignoreConfigRejected(ac.RebuildConfigIfDirty())
}

// SaveMachineTailscaleExitNode — Save choice панели Remote: запись в профиль
// машины. Конфиг машины пересобирает вызывающий.
func (ac *AppController) SaveMachineTailscaleExitNode(machineID, finalTag, value string) error {
	if ac == nil || ac.FileService == nil {
		return fmt.Errorf("FileService not initialized")
	}
	if err := WriteTailscaleExitNodeChoice(ac.FileService.Layout.Data, machineID, finalTag, value); err != nil {
		return err
	}
	ac.publishStateWritten(events.StateSourceAppSetting, []string{"sources"}, constants.ConfigTargetRemote, machineID)
	return nil
}

// WriteTailscaleExitNodeChoice пишет value в `exit_node` тела своего узла
// профиля machineID ("" — Local; value "" убирает поле) и сохраняет его
// state.json. Конфиг не пересобирается: у Local это делает
// SaveTailscaleExitNode, у удалённой машины — сборка её визарда
// (configurator.RebuildMachineConfig), единственный путь к её config.json.
//
// У узла с источником-телом (`singbox_outbound`, вид json) правится текст
// источника, тело материализуется из него — тем же путём, что Apply вкладки
// JSON. У узла из ссылки или INI правится тело, происхождение не меняется
// (MaterializeEditedBody), как у правки тела узла с таким источником.
func WriteTailscaleExitNodeChoice(d paths.DataDir, machineID, finalTag, value string) error {
	err := state.Update(tailscaleExitStatePath(d, machineID), func(s *state.State) error {
		return setTailscaleExitNode(s, finalTag, value)
	})
	if err != nil {
		return err
	}
	debuglog.InfoLog("tailscale: exit node choice saved to the node body")
	return nil
}

func setTailscaleExitNode(s *state.State, finalTag, value string) error {
	node := findOwnTailscaleNode(s, finalTag)
	if node == nil {
		return errNoOwnTailscaleNode
	}
	jsonOrigin := node.Origin == nil || node.Origin.IsJSON()
	src := []byte(node.Body)
	if jsonOrigin && node.Origin != nil && strings.TrimSpace(node.Origin.Raw) != "" {
		src = []byte(node.Origin.Raw)
	}
	edited, err := SetBodyTopLevelString(src, tailscaleExitNodeField, strings.TrimSpace(value))
	if err != nil {
		return fmt.Errorf("edit node body: %w", err)
	}
	var mat *config.ServerNodeMaterial
	if jsonOrigin {
		mat, err = config.MaterializeServerNode("", json.RawMessage(edited))
	} else {
		mat, err = config.MaterializeEditedBody(json.RawMessage(edited))
	}
	if err != nil {
		return err
	}
	before := node.Body
	node.Body = mat.Body
	node.ReplaceDerivedWarnings(mat.Warnings)
	node.RevalidateCoreVerdictAfterBodyChange(before)
	if jsonOrigin {
		o := state.Origin{}
		if node.Origin != nil {
			o = *node.Origin
		}
		o.Kind = mat.OriginKind
		o.Raw = mat.OriginRaw
		node.Origin = &o
	}
	return nil
}
