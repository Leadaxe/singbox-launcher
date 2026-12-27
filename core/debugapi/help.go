// File help.go — классы команд и полная справка GET /help?format=json
// (SPEC 223). Сами параметры и тела — в help_docs.go.
package debugapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"singbox-launcher/internal/debuglog"
)

// Класс команды: что может сделать её вызов. По нему AI-чат решает, исполнить
// вызов сразу или спросить человека, поэтому класс задаёт лаунчер, а не модель.
const (
	// ClassRead — чтение: любой GET, замеры и проверки, которые ничего не
	// сохраняют.
	ClassRead = "read"
	// ClassChange — пишет на этом компьютере, и это можно вернуть.
	ClassChange = "change"
	// ClassDangerous — удаление, замена списка целиком, остановка ядра, любое
	// изменение на удалённой машине, сырые вызовы, связь со службой, impair.
	ClassDangerous = "dangerous"
)

// classMeanings — расшифровка классов в справке.
var classMeanings = map[string]string{
	ClassRead:      "reads or measures, stores nothing",
	ClassChange:    "changes something on this computer; can be undone",
	ClassDangerous: "deletes, replaces a whole list, stops the core, changes a remote machine, or is a raw call",
}

// classOf — класс записи; забытый класс читается как самый строгий.
func classOf(e apiEndpoint) string {
	switch e.Class {
	case ClassRead, ClassChange, ClassDangerous:
		return e.Class
	}
	return ClassDangerous
}

// HelpRoute — запись полной справки: один метод одного пути. Params и Body —
// JSON (helpParam[] и helpBody); пустые, когда команда их не берёт.
type HelpRoute struct {
	Method      string          `json:"method"`
	Path        string          `json:"path"`
	Class       string          `json:"class"`
	Description string          `json:"description"`
	Params      json.RawMessage `json:"params,omitempty"`
	Body        json.RawMessage `json:"body,omitempty"`
	// Screens — экраны, которые открывает команда; у лаунчера таких нет, поле
	// держит форму справки L×Box.
	Screens []string `json:"screens"`
}

// helpParam — параметр пути или строки запроса.
type helpParam struct {
	Name        string `json:"name"`
	In          string `json:"in"` // path | query
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// helpField — поле тела запроса.
type helpField struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// helpBody — тело запроса: поля и готовый пример.
type helpBody struct {
	Description string          `json:"description,omitempty"`
	Fields      []helpField     `json:"fields"`
	Example     json.RawMessage `json:"example"`
}

// endpointDoc — то, чего нет в строке таблицы. Всё необязательно: без
// Description в справку идёт Summary, параметры пути дописываются сами.
type endpointDoc struct {
	Description string
	Query       []helpParam
	Body        *helpBody
}

// remoteMachinePrefix — пути одной машины. Её /state/*, /backup/*, /chains/* и
// /impair/* — зеркала локальных команд с теми же телами, и описание у них общее.
const remoteMachinePrefix = "/remote/machines/{id}"

// Чем зеркало отличается от локальной команды.
const (
	remoteMirrorNote  = " Acts on the profile of the remote machine, not on this computer."
	remoteCoreNote    = " Runs on the core of the machine, not of this computer. 502 — the machine is unreachable."
	remoteMirrorBuild = " Its config is not rebuilt (config_rebuilt false): when the edits are done, POST /remote/machines/{id}/config/rebuild."
)

// bodyParamsNote — у команд, где работает withBodyParams.
const bodyParamsNote = " Query parameters may be sent in the address or in a JSON body; the address wins, an unknown field → 400."

// coreCheckNote — слова о проверке ядром (state_core_check.go): правило одно, и строка
// справки следует за ним сама.
func coreCheckNote(e apiEndpoint) string {
	switch {
	case e.Method == http.MethodGet || e.Method == http.MethodDelete || coreCheckExempt[e.Method+" "+e.Path] != "":
	case strings.HasPrefix(e.Path, "/state/") && strings.HasSuffix(e.Path, "/enabled"):
		return coreOnNote
	case strings.HasPrefix(e.Path, "/state/"), e.Path == "/warp":
		return coreNote
	}
	return ""
}

func docOf(e apiEndpoint) endpointDoc {
	if doc, ok := endpointDocs[e.Method+" "+e.Path]; ok {
		doc.Description += coreCheckNote(e)
		return doc
	}
	local := strings.TrimPrefix(e.Path, remoteMachinePrefix)
	if local != e.Path && (strings.HasPrefix(local, "/chains/") || strings.HasPrefix(local, "/impair/") || strings.HasPrefix(local, "/taildrop/")) {
		doc, ok := endpointDocs[e.Method+" "+local]
		if ok {
			doc.Description += remoteCoreNote
		}
		return doc
	}
	if local == e.Path || !(strings.HasPrefix(local, "/state/") || strings.HasPrefix(local, "/backup/") || strings.HasPrefix(local, "/warp")) {
		return endpointDoc{}
	}
	doc, ok := endpointDocs[e.Method+" "+local]
	if !ok {
		return endpointDoc{}
	}
	text := strings.Replace(doc.Description, rebuiltNote, "", 1)
	text = strings.Replace(text, noRebuild, "", 1) + remoteMirrorNote
	if e.Method != http.MethodGet {
		text += remoteMirrorBuild
	}
	doc.Description = text
	return doc
}

// pathParamDocs — смысл мест {…} в путях.
var pathParamDocs = map[string]string{
	"id":       "machine id from GET /remote/machines",
	"tag":      "chain tag from GET /chains (of a machine — GET /remote/machines/{id}/chains), URL-encoded",
	"outbound": "tag of the impair outbound, URL-encoded",
	"node":     "node tag, URL-encoded",
	"conn_id":  "connection id from GET /remote/machines/{id}/connections",
	"key":      "client key from GET /remote/machines/{id}/clients, URL-encoded",
	"name":     "resource file name from GET /remote/machines/{id}/resources",
	"snapshot": "snapshot name from GET /snapshots",
}

// helpPath — путь для справки: префиксный маршрут называет свой хвост.
func helpPath(path string) string {
	if strings.HasSuffix(path, "/") && path != "/" {
		return path + "{id}"
	}
	return path
}

// discoveryRows — сами команды обнаружения: в таблице их нет (она описывает
// себя ими), но класс и описание нужны и им.
func discoveryRows() []apiEndpoint {
	return []apiEndpoint{
		{"GET", "/", ClassRead, true, "Manifest: versions, capabilities, endpoint list", nil},
		{"GET", "/help", ClassRead, true, "Endpoint list; ?format=json — full reference with classes, parameters and bodies", nil},
	}
}

func helpRoutes(eps []apiEndpoint) []HelpRoute {
	rows := append(discoveryRows(), eps...)
	out := make([]HelpRoute, 0, len(rows))
	for _, e := range rows {
		doc := docOf(e)
		route := HelpRoute{
			Method: e.Method, Path: helpPath(e.Path), Class: classOf(e),
			Description: doc.Description, Screens: []string{},
		}
		if route.Description == "" {
			route.Description = e.Summary
		}
		if takesBodyParams(e.Method, doc) {
			route.Description += bodyParamsNote
		}
		params := append(pathParams(route.Path), doc.Query...)
		if len(params) > 0 {
			route.Params = helpJSON(route, params)
		}
		if doc.Body != nil {
			route.Body = helpJSON(route, doc.Body)
		}
		out = append(out, route)
	}
	return out
}

func pathParams(path string) []helpParam {
	if strings.HasPrefix(path, "/traffic/sessions/") {
		return []helpParam{{Name: "id", In: "path", Required: true, Description: "session id from GET /traffic/sessions"}}
	}
	var out []helpParam
	for _, seg := range strings.Split(path, "/") {
		if name := strings.TrimSuffix(strings.TrimPrefix(seg, "{"), "}"); len(name) == len(seg)-2 {
			out = append(out, helpParam{Name: name, In: "path", Required: true, Description: pathParamDocs[name]})
		}
	}
	return out
}

func helpJSON(route HelpRoute, v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		// Возможно только при битом примере в help_docs.go.
		debuglog.ErrorLog("debugapi: help of %s %s: %v", route.Method, route.Path, err)
		return nil
	}
	return raw
}
