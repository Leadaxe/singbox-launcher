package stateedit

// Запись тела узла: её зовут и окно сервера, и Debug API. Окно показывает отказ
// (BodyRefusal) своими словами, API — текстом Error.

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/state"
)

// BodyRefusal — почему тело не записано. Заполнено одно поле.
type BodyRefusal struct {
	// Missing — обязательные поля формы, которых в теле нет.
	Missing []string
	// Range — значение вне границ формы.
	Range *registry.FormRangeViolation
	// Warning — правило реестра, которое сняло значение или отвергло узел.
	Warning *state.NodeWarning
	// Path — значение снято, а правило себя не назвало.
	Path string
}

func (e *BodyRefusal) Error() string {
	switch {
	case len(e.Missing) > 0:
		return "required: " + strings.Join(e.Missing, ", ")
	case e.Range != nil:
		return fmt.Sprintf("%s must be within %s…%s", e.Range.Path, RangeEdge(e.Range.Min), RangeEdge(e.Range.Max))
	case e.Warning != nil:
		return warningText(*e.Warning)
	}
	return e.Path + " is unknown or has an invalid value for this type of server"
}

// RangeEdge — граница диапазона формы; "" — границы нет.
func RangeEdge(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// warningText — код реестра словами: «reality key is invalid (tls.reality.public_key)».
func warningText(w state.NodeWarning) string {
	text := w.Code
	if reg, err := registry.Get(); err == nil {
		params := map[string]string{"path": w.Path, "value": w.Value}
		for k, v := range w.Params {
			params[k] = v
		}
		if title, _, ok := reg.WarningText(w.Code, "en", params); ok && title != "" {
			text = title
		}
	}
	if w.Path != "" && !strings.Contains(text, w.Path) {
		text += " (" + w.Path + ")"
	}
	return text
}

func refusedBy(w nodeflow.Warning) *BodyRefusal {
	return &BodyRefusal{Warning: &config.StateWarnings([]nodeflow.Warning{w})[0]}
}

// SchemeOfBody — схема реестра по типу тела; "" — реестр такого узла не знает.
func SchemeOfBody(ob map[string]interface{}) string {
	t, _ := ob["type"].(string)
	reg, err := registry.Get()
	if err != nil {
		return ""
	}
	scheme, _ := reg.NodeSchemeForSingboxType(t)
	return scheme
}

// WriteBody пишет собранное тело ob в узел: правила реестра → порядок ключей →
// тип, коды узла заново, вердикт ядра о прежнем теле снят. Отказ уровня узла и
// снятый ключ из keep — откат: узел остаётся прежним.
//
// У узла с источником-телом источник правится вместе с телом, иначе «Regen from
// raw» вернул бы прежние поля. Запись без смены тела источник не трогает:
// набранный текст с комментариями иначе стал бы голым телом.
func WriteBody(node *state.Node, scheme string, ob map[string]interface{}, keep []string) error {
	res := nodeflow.Sanitize(scheme, ob)
	if res.Drop != nil {
		return refusedBy(*res.Drop)
	}
	for _, k := range keep {
		if _, sent := ob[k]; !sent {
			continue
		}
		if _, kept := res.Clean[k]; kept {
			continue
		}
		for _, w := range res.Warnings {
			if w.Path == k {
				return refusedBy(w)
			}
		}
		return &BodyRefusal{Path: k}
	}
	emitted, err := nodeflow.Emit(scheme, res.Clean)
	if err != nil {
		return err
	}
	// Emit снимает managed-ключ "type" — вернуть его обязан пишущий тело.
	stamped, err := config.StampBodyType(scheme, emitted, ob)
	if err != nil {
		return err
	}
	before := node.Body
	node.Body = stamped
	node.ReplaceDerivedWarnings(config.StateWarnings(res.Warnings))
	node.RevalidateCoreVerdictAfterBodyChange(before)
	if (node.Origin == nil || node.Origin.IsJSON()) && !SameJSON(before, stamped) {
		// Новый экземпляр, а не правка на месте: копии узла делят *Origin.
		o := state.Origin{}
		if node.Origin != nil {
			o = *node.Origin
		}
		o.Kind, o.Raw = state.OriginKindSingbox, string(stamped)
		node.Origin = &o
	}
	return nil
}

// SourceAfterWrite — исходник после WriteBody; before — тело до правки. Свой узел
// (own) со сменившимся телом получает исходником записанное тело: ссылка или INI
// больше не хранятся, связь с подпиской (origin.subUrl) снята, и следующая
// заливка правку не перепишет. Узел подписки живёт по правилам подписки. true —
// узел отвязан от подписки.
func SourceAfterWrite(node *state.Node, before json.RawMessage, own bool) bool {
	if !own || node == nil || len(node.Body) == 0 || SameJSON(node.Body, before) {
		return false
	}
	unlinked := node.Origin != nil && node.Origin.SubURL != ""
	node.Origin = &state.Origin{Kind: state.OriginKindSingbox, Raw: string(node.Body)}
	return unlinked
}

// SameJSON — одно ли значение у двух JSON-текстов: порядок ключей и пробелы не в
// счёт.
func SameJSON(a, b []byte) bool { return string(a) == string(b) || sameJSON(a, b) }

// JudgeForm — примет ли форма тело: обязательные поля и границы формы у тех, о
// ком drawn говорит «да», правила реестра, и каждое значение из paths дошло до
// тела. nil — годно. Пути — от корня тела («peers.0.address»). Коды на прочих
// путях форму не останавливают: их покажет узел.
func JudgeForm(reg *registry.Registry, scheme string, body map[string]interface{}, drawn func(path string) bool, paths []string) *BodyRefusal {
	if st, ok := reg.FormState(scheme, body); ok {
		var missing []string
		for _, p := range st.Missing {
			if drawn(p) {
				missing = append(missing, p)
			}
		}
		if len(missing) > 0 {
			return &BodyRefusal{Missing: missing}
		}
		for i := range st.OutOfRange {
			if drawn(st.OutOfRange[i].Path) {
				return &BodyRefusal{Range: &st.OutOfRange[i]}
			}
		}
	}
	res := nodeflow.Sanitize(scheme, body)
	if res.Drop != nil {
		return refusedBy(*res.Drop)
	}
	for _, path := range paths {
		sent, has := registry.FormValue(body, path)
		if !has {
			continue
		}
		kept, still := registry.FormValue(res.Clean, path)
		if still && sameListLen(sent, kept) {
			continue
		}
		for _, w := range res.Warnings {
			if warnsAt(w.Path, path) {
				return refusedBy(w)
			}
		}
		if !still {
			return &BodyRefusal{Path: path}
		}
	}
	return nil
}

// warnsAt — относится ли код с путём санитайзера at к пути формы path: у
// санитайзера элемент массива в скобках («peers[0].address»).
func warnsAt(at, path string) bool {
	parts := strings.Split(path, ".")
	want := parts[0]
	for _, p := range parts[1:] {
		if _, err := strconv.Atoi(p); err == nil {
			want += "[" + p + "]"
		} else {
			want += "." + p
		}
	}
	return at == want || strings.HasPrefix(at, want+"[") || strings.HasPrefix(at, want+".")
}

// sameListLen — у списка не снято ни одного элемента: снятый — тоже отказ, его
// набрали.
func sameListLen(a, b interface{}) bool {
	la, ok := a.([]interface{})
	if !ok {
		return true
	}
	switch lb := b.(type) {
	case []interface{}:
		return len(la) == len(lb)
	case []string:
		return len(la) == len(lb)
	}
	return true
}

// ApplyBodyText — Apply вкладки JSON: текст → тело узла. Ввод — JSON любого
// диалекта (контракт 1.1.165, PARSING_PRINCIPLES §11): вид решает реестр, документ
// обрезается до узловых массивов, у массива берётся первый элемент; об остатке
// говорит BodyTextDropsRest. Ошибка — откат: узел не тронут.
//
// own — узел свой: сервер в корне или член папки. Его источник заменяется
// введённым текстом, а тело sing-box авторское (§10): реестр на нём сообщает, а не
// правит. У узла подписки вид и исходник переживают правку, и правила применяются
// как у обычного тела; связь с подпиской снята.
func ApplyBodyText(node *state.Node, text string, own bool) error {
	if node == nil {
		return errors.New("no node")
	}
	in, err := config.PrepareJSONSourceInput(text)
	if err != nil {
		return err
	}
	var mat *config.ServerNodeMaterial
	if !own && node.Origin != nil && !node.Origin.IsJSON() {
		mat, err = config.MaterializeEditedBody(json.RawMessage(in.Source))
	} else {
		mat, err = config.MaterializeServerNode("", json.RawMessage(in.Source))
	}
	if err != nil {
		return err
	}
	setMaterial(node, mat)
	// Origin пересаживается на новый экземпляр: копии узла его делят.
	if node.Origin == nil || own {
		node.Origin = &state.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw}
		return nil
	}
	o := *node.Origin
	if o.IsJSON() {
		// Regen обязан пересобирать то тело, что видит человек.
		o.Kind, o.Raw = mat.OriginKind, mat.OriginRaw
	}
	o.SubURL = ""
	node.Origin = &o
	return nil
}

// setMaterial — тело и коды нового разбора. Коды прежние замещаются целиком (Л5);
// вердикт ядра снимает смена тела, а не пересчёт (SPEC 132, PARSING_PRINCIPLES §9.4).
func setMaterial(node *state.Node, mat *config.ServerNodeMaterial) {
	before := node.Body
	node.Body = mat.Body
	node.ReplaceDerivedWarnings(mat.Warnings)
	node.RevalidateCoreVerdictAfterBodyChange(before)
}

// BodyTextDropsRest — осталось ли во вводе JSON что-то кроме сохранённого
// источника: ключи документа вне узловых массивов или элементы массива после
// первого (PARSING_PRINCIPLES §11 п.2).
func BodyTextDropsRest(text string) bool {
	in, err := config.PrepareJSONSourceInput(text)
	return err == nil && in.RestDropped
}

// RebuildBody — Regen: тело собирается заново из текста raw, и он становится
// исходником узла. Вид определяется по тексту, а не берётся из хранимого: JSON,
// вставленный в исходник ссылочного узла, иначе разбирался бы как ссылка. Ошибка
// — откат.
func RebuildBody(node *state.Node, raw string) error {
	if node == nil || node.Origin == nil {
		return errors.New("no origin to regenerate from")
	}
	if raw == "" {
		return errors.New("origin is empty")
	}
	var mat *config.ServerNodeMaterial
	var err error
	if subscription.IsJSONOriginText(raw) {
		in, inErr := config.PrepareJSONSourceInput(raw)
		if inErr != nil {
			return inErr
		}
		mat, err = config.MaterializeServerNode("", json.RawMessage(in.Source))
	} else {
		mat, err = config.MaterializeServerNode(raw, nil)
	}
	if err != nil {
		return err
	}
	setMaterial(node, mat)
	node.Origin = &state.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw}
	return nil
}

// Поля роли узла Tailscale в теле.
const (
	keyAdvertiseExit   = "advertise_exit_node"
	keyExitNode        = "exit_node"
	keyDisableTaildrop = "disable_taildrop"
	keyAcceptRoutes    = "accept_routes"
	keyExitLAN         = "exit_node_allow_lan_access"
)

var tailscaleRoleKeys = []string{keyAdvertiseExit, keyExitNode, keyDisableTaildrop, keyAcceptRoutes}

// TailscaleRole — роль узла в tailnet.
type TailscaleRole struct {
	AdvertiseExit bool
	ExitNode      string
	// AllowTaildrop — в теле явное `disable_taildrop: false`. Поля нет —
	// выключено: сборка пишет true (контракт 1.1.150).
	AllowTaildrop bool
	AcceptRoutes  bool
}

// TailscaleRoleOf — роль из тела.
func TailscaleRoleOf(ob map[string]interface{}) TailscaleRole {
	var r TailscaleRole
	r.AdvertiseExit, _ = ob[keyAdvertiseExit].(bool)
	exit, _ := ob[keyExitNode].(string)
	r.ExitNode = strings.TrimSpace(exit)
	disabled, set := ob[keyDisableTaildrop].(bool)
	r.AllowTaildrop = set && !disabled
	r.AcceptRoutes, _ = ob[keyAcceptRoutes].(bool)
	return r
}

// setIn пишет роль в тело. Выключенное поле удаляется: умолчание ядра то же. Роли
// исключают друг друга: у узла, который сам выход, чужой не пишется — ядро с парой
// не стартует. `exit_node_allow_lan_access` живёт, пока есть чужой выход.
func (r TailscaleRole) setIn(ob map[string]interface{}) {
	for _, k := range tailscaleRoleKeys {
		delete(ob, k)
	}
	exit := strings.TrimSpace(r.ExitNode)
	switch {
	case r.AdvertiseExit:
		ob[keyAdvertiseExit] = true
	case exit != "":
		ob[keyExitNode] = exit
	}
	if _, has := ob[keyExitNode]; !has {
		delete(ob, keyExitLAN)
	}
	if r.AllowTaildrop {
		ob[keyDisableTaildrop] = false
	}
	if r.AcceptRoutes {
		ob[keyAcceptRoutes] = true
	}
}

// WriteTailscaleRole пишет роль в тело узла; прочие поля целы. Ошибка — откат.
func WriteTailscaleRole(node *state.Node, r TailscaleRole) error {
	ob := map[string]interface{}{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return err
	}
	r.setIn(ob)
	return WriteBody(node, SchemeOfBody(ob), ob, tailscaleRoleKeys)
}
