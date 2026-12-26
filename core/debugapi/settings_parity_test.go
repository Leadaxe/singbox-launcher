package debugapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/mixin"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
	"singbox-launcher/ui/configurator/business"
)

// Каждая настройка, которую пишут окна, меняется и через Debug API.
//
// Окон тест не читает: он сверяет данные, которые они пишут. По полям записей
// (reflect) и переменным шаблона проходит TestEverySettingHasAPICall, и у каждого
// поля должно быть одно из двух: вызов API или строка parityExceptions с причиной.
//
// Вызов доказывается делом: обработчику уходит поле с заведомо негодным значением.
// Он обязан назвать это поле в отказе или записать его; «unknown field» значит, что
// поля он не знает, а согласие без записи — что присланное никто не прочитал. У полей верхнего уровня имя должно
// стоять и в справке команды.
//
// Чего тест НЕ поймает:
//   - ключи внутри целых кусков JSON: тело сервера, правила, DNS-сервера и
//     DNS-правила, options Направления, запись правила импорта;
//   - то, что хранится не в этих записях: автозапуск Windows, порядок в списках,
//     права AI-чата, реестр Windows, файлы рядом с настройками;
//   - кнопки, которые ничего не сохраняют: обновить, скачать, проверить;
//   - неверную причину в исключении и запрет обработчика на годное значение:
//     проверяется, что поле он читает, а не что он с ним делает.

// apiCall — где поле принимается: "МЕТОД путь?запрос" и место в теле, например
// "tag", "replace.mode", "members[].tag".
type apiCall struct{ call, path string }

// parityRecord — запись, поля которой сверяются. Одноимённое поле принимает api;
// пустой api.call — у записи нет общего вызова, каждое поле нужно назвать.
type parityRecord struct {
	name, screen string
	typ          any
	api          apiCall
}

const (
	callServer       = "PATCH /state/servers?tag=NL"
	callChain        = "PATCH /state/chains?tag=Hops"
	callGroup        = "PATCH /state/groups?tag=Best"
	callFolder       = "PATCH /state/folders?folder=Work"
	callSubscription = "PATCH /state/subscriptions?subscription=Provider"
	callDirection    = "PATCH /state/directions?tag=Mine"
	callRule         = "PATCH /state/rule?name=work"
	callMachine      = "PATCH /remote/machines/m1"
)

var parityRecords = []parityRecord{
	{"state", "Configurator", state.State{}, apiCall{}},
	{"server", "Sources → server", state.Node{}, apiCall{callServer, ""}},
	{"chain", "Sources → chain", state.Node{}, apiCall{callChain, ""}},
	{"group", "Sources → auto group", state.Node{}, apiCall{callGroup, ""}},
	{"folder", "Sources → folder", state.Source{}, apiCall{callFolder, ""}},
	{"subscription", "Sources → subscription", state.Source{}, apiCall{callSubscription, ""}},

	{"tag_policy", "Sources → folder, subscription", state.TagPolicy{}, apiCall{}},
	{"update", "Sources → subscription", state.UpdateSpec{}, apiCall{}},
	{"identity", "Sources → subscription", state.SubscriptionIdentity{}, apiCall{callSubscription, "identity"}},
	{"replace", "Sources → folder, subscription → Group", state.FolderReplace{}, apiCall{callFolder, "replace"}},
	{"replace.auto", "Sources → folder, subscription → Group", state.AutoStrategy{}, apiCall{callFolder, "replace.auto"}},
	{"double_copy", "Sources → Tailscale server", state.TaildropPeer{}, apiCall{callServer, "taildrop_double_copy"}},
	{"chain_body", "Sources → chain", configtypes.SourceChain{}, apiCall{callChain, ""}},
	{"group_body", "Sources → auto group", state.AutoGroup{}, apiCall{callGroup, ""}},
	{"group_member", "Sources → auto group", state.NodeLink{}, apiCall{callGroup, "members[]"}},
	{"group_strategy", "Sources → auto group", state.AutoStrategy{}, apiCall{callGroup, "strategy"}},

	{"direction", "Directions", configtypes.Direction{}, apiCall{callDirection, ""}},
	{"direction_auto", "Directions → Auto-select", configtypes.DirectionAuto{}, apiCall{callDirection, "auto"}},
	{"rule", "Rules", state.Rule{}, apiCall{callRule, ""}},
	{"rule_dns", "Rules → DNS", state.RuleDNS{}, apiCall{callRule, "dns"}},
	{"rule_resolve", "Rules → IP version", state.RuleResolve{}, apiCall{callRule, "resolve"}},
	{"dns", "DNS", state.DNSOptions{}, apiCall{"PATCH /state/dns", ""}},
	{"dns_server", "DNS → server", state.DNSServer{}, apiCall{"PATCH /state/dns/servers?tag=mydns", ""}},
	{"dns_rule", "DNS → rule", state.DNSRule{}, apiCall{"PATCH /state/dns/rule?key=lan", ""}},
	{"mixin", "Mixins", mixin.Mixin{}, apiCall{"PATCH /state/mixins?id=MIX", ""}},
	{"warp", "Sources → Add WARP", state.WarpAccountsSection{}, apiCall{}},
	{"warp_wg", "Sources → Add WARP", state.WarpWGAccount{}, apiCall{}},
	{"warp_masque", "Sources → Add WARP", state.WarpMasqueAccount{}, apiCall{}},

	{"settings", "Settings of the launcher", locale.Settings{}, apiCall{"PATCH /settings", ""}},
	{"machine", "Remote → machine", services.RemoteDaemon{}, apiCall{callMachine, ""}},
}

// parityCalls — поля, которые принимаются под другим именем или другой командой.
// good — годное значение для команд, чей отказ поля не называет.
var parityCalls = []struct {
	records, field string
	api            apiCall
	good           string
}{
	{"server", "enabled", apiCall{"PATCH /state/servers/enabled?tag=NL&dry_run=1", "enabled"}, `false`},
	{"folder", "enabled", apiCall{"PATCH /state/folders/enabled?folder=Work&dry_run=1", "enabled"}, `false`},
	{"subscription", "enabled", apiCall{"PATCH /state/subscriptions/enabled?subscription=Provider&dry_run=1", "enabled"}, `false`},
	{"chain", "body", apiCall{callChain, "rewrite"}, ""},
	{"group", "group", apiCall{callGroup, "members"}, ""},
	{"folder", "tag_policy", apiCall{callFolder, "tag_prefix"}, ""},
	{"subscription", "tag_policy", apiCall{callSubscription, "tag_prefix"}, ""},
	{"folder", "nodes", apiCall{"POST /state/servers", "folder"}, ""},
	{"tag_policy", "prefix", apiCall{callFolder, "tag_prefix"}, ""},
	{"tag_policy", "postfix", apiCall{callFolder, "tag_postfix"}, ""},
	{"subscription", "update", apiCall{callSubscription, "update_interval_hours"}, ""},
	{"update", "interval_hours", apiCall{callSubscription, "update_interval_hours"}, ""},
	{"direction", "disabled", apiCall{callDirection, "enabled"}, ""},
	{"rule", "num", apiCall{"POST /state/rules/move", "rule"}, ""},
	{"warp_wg", "license", apiCall{"POST /warp", "licenseKey"}, ""},
	{"state", "TargetPlatform", apiCall{callMachine, "goos"}, ""},
	{"state", "TargetArch", apiCall{callMachine, "goarch"}, ""},
	{"settings", "subscription_user_agent", apiCall{"PATCH /settings/user-agent", "user_agent"}, ""},
	{"settings", "core_backend_mode", apiCall{"POST /daemon/engine", "mode"}, ""},
	{"settings", "daemon_address", apiCall{"PATCH /daemon/settings", "addr"}, ""},
	{"settings", "daemon_secret", apiCall{"PATCH /daemon/settings", "secret"}, ""},
	{"machine", "order", apiCall{"POST /remote/machines/reorder", "order"}, `["m1"]`},
}

// Причины исключений.
const (
	ownWork      = "the launcher writes it by itself"
	providerData = "data of the provider"
	whatItIs     = "what the record is or its id: set when it is added, not changed later"
	otherKind    = "another kind of record has it"
	noWindow     = "no window has it: it comes only from an imported copy or a file edited by hand"
	belowHere    = "a list or an object with a record of its own in this test"
	oldForm      = "a form of older files: only read"
	debugAPIOwn  = "closed on purpose: switching on, the port and the token of the Debug API itself"
	windowView   = "the look of a window"
)

// parityExceptions — поля без вызова. Причина обязательна; поле, которого больше
// нет или которое уже принимается под своим именем, из таблицы убирают.
var parityExceptions = []struct{ records, fields, reason string }{
	// Ветки, которые ещё не влиты: строка уходит вместе с вливанием.
	{"server", "body origin", "pending: branch claude/api-node-body"},
	{"state", "Comment", "pending: branch claude/api-misc, named states"},

	{"state", "Sources Directions Rules DNS Mixins WarpAccounts", belowHere},
	{"state", "Vars", "checked by the names of the template"},
	{"state", "Version ID CreatedAt UpdatedAt LatePresetsSeeded Migrations Migration", ownWork},
	{"state", "ParserConfig Defaults ConfigParams SelectableRuleStates CustomRules RulesLibraryMerged DNSOptions", oldForm},
	{"state", "Target", "whose settings these are: this computer or a machine"},

	{"server chain group", "kind", whatItIs},
	{"folder subscription", "kind id", whatItIs},
	{"server chain group folder subscription", "service state_dir_id reason warnings rule_tag rule_changes disabled_by_rule", ownWork},
	{"server chain group folder subscription", "skip_presets", oldForm},
	{"chain group", "origin detour handshake_detour skip_tailscale_presets allow_local allow_lan allow_gateway own_routes disable_taildrop_commands disable_taildrop_autosave taildrop_double_copy", otherKind},
	{"folder subscription", "tag origin body hops group handshake_detour skip_tailscale_presets allow_local allow_lan allow_gateway own_routes disable_taildrop_commands disable_taildrop_autosave taildrop_double_copy", otherKind},
	{"server", "hops group", otherKind},
	{"chain", "group", otherKind},
	{"group", "body hops", otherKind},
	{"folder", "url identity relays_in_directions skip max_nodes import_rules import_rules_enabled update meta update_status pending_disabled", otherKind},
	{"subscription", "nodes meta", providerData},
	{"subscription", "update_status pending_disabled", ownWork},
	{"subscription", "skip max_nodes", noWindow},
	{"update", "auto_refresh", noWindow},
	{"identity", "device_os ver_os device_model", noWindow},
	{"group_body", "group_type default", noWindow},

	{"direction", "ref", whatItIs},
	{"direction", "updates", "the changes over the template: every field of the Direction lands there"},
	{"direction", "required", "a mark of the template"},
	{"rule dns_rule", "kind id ref", whatItIs},
	{"rule", "refs", oldForm},
	{"dns_server", "kind ref", whatItIs},
	{"mixin", "id", whatItIs},
	{"warp", "wg masque", belowHere},
	{"warp_wg", "private_key peer_public client_v4 client_v6 client_id device_id token account_id warp_plus created_at", "data of the registration with Cloudflare"},
	{"warp_masque", "private_key_der server_pub_der client_v4 client_v6 server port device_id token created_at", "data of the registration with Cloudflare"},

	{"settings", "debug_api_enabled debug_api_token debug_api_port", debugAPIOwn},
	{"settings", "mixin_hints_off", windowView},
	{"settings", "auto_ping_after_connect_max_proxies", noWindow},
	{"settings", "last_template_launcher_version last_locale_launcher_version last_launcher_version last_core_version config_data_root config_core_version config_state_print first_run_notice_shown hidden_data_notice_shown storage_leftover daemon_unsafe_notice_version daemon_system_proxy", ownWork},
	{"settings", "daemon_server_fingerprint", "set by pairing: POST /daemon/pair"},
	{"machine", "id", whatItIs},
	{"machine", "server_fingerprint", "set by pairing: POST /remote/machines, …/repair"},
	{"machine", "state_dir resources_dir added_at passport last_auto_deploy auto_deploy_progress left_out built", ownWork},
	{"machine", "core_warn_ack", "«Don't ask again» of the Deploy window: the API deploys without that question"},
}

// parityVarCalls — переменные шаблона, у которых своя команда.
var parityVarCalls = map[string]apiCall{
	"route_final": {"PATCH /state/route", "final"},
}

// parityVarExceptions — видимые переменные шаблона и пресетов ("пресет:имя") без
// вызова, с причиной.
var parityVarExceptions = map[string]string{}

// recordFields — имена полей записи: ключи JSON, у структуры без тегов — имена Go.
func recordFields(t reflect.Type) []string {
	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		switch {
		case f.Anonymous && name == "":
			out = append(out, recordFields(f.Type)...)
		case f.PkgPath != "" || name == "-":
		case name == "":
			out = append(out, f.Name)
		default:
			out = append(out, name)
		}
	}
	return out
}

type parityBench struct {
	t    *testing.T
	api  http.Handler
	docs map[string]map[string]bool // "МЕТОД путь" → поля тела по справке
}

func (b *parityBench) send(method, path, body string) (int, string) {
	rec := httptest.NewRecorder()
	b.api.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rec.Code, rec.Body.String()
}

// parityBodyBase — поля, без которых команда не читает остальных.
var parityBodyBase = map[string][]string{"PATCH /state/dns": {"servers", "rules"}}

// parityBody — тело команды call, в котором по адресу path стоит value.
func parityBody(call, path, value string) string {
	parts := strings.Split(path, ".")
	for i := len(parts) - 1; i >= 0; i-- {
		name := strings.TrimSuffix(parts[i], "[]")
		if name != parts[i] {
			value = "[" + value + "]"
		}
		value = fmt.Sprintf(`{%q:%s}`, name, value)
	}
	for _, field := range parityBodyBase[call] {
		if field != path {
			value = fmt.Sprintf(`{%q:[],%s`, field, value[1:])
		}
	}
	return value
}

func joinPath(parent, field string) string {
	if parent == "" {
		return field
	}
	return parent + "." + field
}

// takes — принимает ли команда поле; why — почему нет. Негодное значение — число
// с дробью: таких настроек нет.
func (b *parityBench) takes(api apiCall, good string) (why string) {
	method, path, _ := strings.Cut(api.call, " ")
	leaf := api.path[strings.LastIndex(api.path, ".")+1:]
	if leaf == api.path {
		key := method + " " + strings.Replace(strings.Split(path, "?")[0], "/machines/m1", "/machines/{id}", 1)
		if fields, ok := b.docs[key]; !ok {
			return "the reference has no " + key
		} else if !fields[leaf] {
			return fmt.Sprintf("the reference of %s has no field %q", key, leaf)
		}
	}
	strange := strings.TrimSuffix(api.path, leaf) + "no_such_field"
	code, text := b.send(method, path, parityBody(api.call, strange, "1"))
	// Незнакомое поле команда отвергает или молча пропускает. Иной отказ — до полей
	// дело не дошло, и ответ о них ничего не скажет; good без отказа — тоже.
	if good == "" && code >= 300 && !strings.Contains(text, "unknown field") || good != "" && code < 300 {
		b.t.Fatalf("%s: the answer to the unknown field %s tells nothing about the fields: %d %s", api.call, strange, code, text)
	}
	if good != "" {
		if code, text = b.send(method, path, parityBody(api.call, api.path, good)); code >= 300 {
			return fmt.Sprintf("%d %s", code, text)
		}
		return ""
	}
	code, text = b.send(method, path, parityBody(api.call, api.path, "12.5"))
	switch {
	case strings.Contains(text, "unknown field"):
		return fmt.Sprintf("%d %s", code, text)
	case code < 300 && strings.Contains(text, `"changed":true`): // годится любое значение: оно записано
		return ""
	case code < 400 || code >= 500 || !strings.Contains(text, leaf):
		return fmt.Sprintf("the answer to %s = 12.5 says nothing about the field: %d %s", api.path, code, text)
	}
	return ""
}

func newParityBench(t *testing.T, td *template.TemplateData) *parityBench {
	t.Helper()
	f := &editFacade{data: t.TempDir()}
	f.path, f.td = filepath.Join(t.TempDir(), "state.json"), td
	srv, err := debugapi.NewServer(f)
	if err != nil {
		t.Fatal(err)
	}
	srv.EnableStateEdits(func() debugapi.StateEdits {
		return debugapi.StateEdits{Container: business.PatchContainerInState, FinalTargets: business.FinalTargetsInState}
	})
	srv.EnableStateCopies(func() debugapi.StateCopies {
		return debugapi.StateCopies{Rename: business.RenameNodeInState, Move: business.MoveNodeInState}
	})
	srv.EnableLauncherActions(debugapi.LauncherActions{HideDockSupported: true, ElevateSupported: true})
	srv.EnableDaemon(struct{ debugapi.DaemonFacade }{}) // до службы ни один вызов не доходит
	dir := paths.DataDir(t.TempDir())
	if err := os.MkdirAll(dir.Bin(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir.Bin(), "remote-daemons.json"), []byte(`[{"id":"m1","name":"m1","addr":"127.0.0.1:1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry := services.NewRemoteRegistry(dir)
	srv.EnableRemote(&debugapi.RemoteAPI{Registry: registry, Pool: services.NewTransportPool(registry), DataDir: dir})

	if err := state.UpdateOrCreate(f.path, func(st *state.State) error {
		nl := state.NewServerSource("NL", json.RawMessage(`{"type":"tailscale"}`))
		work := state.NewFolderSource("Work")
		work.Nodes = []state.Node{editServer("w1")}
		work.Replace = &state.FolderReplace{Mode: state.FolderReplaceAuto, Tag: "Fold", Strategy: &state.AutoStrategy{}}
		group := state.Source{ID: "GRP", Node: state.Node{Kind: state.SourceKindAuto, Tag: "Best", Enabled: true,
			Group: &state.AutoGroup{GroupType: "urltest", Members: []state.NodeLink{{Type: configtypes.LinkTypeNode, Tag: "NL"}, {Type: configtypes.LinkTypeNode, Tag: "DE"}}}}}
		st.Sources = []state.Source{nl, state.NewServerSource("DE", editServer("DE").Body), work, group,
			state.NewChainSource("Hops", []state.NodeLink{{Tag: "NL"}, {Tag: "DE"}}),
			state.NewSubscriptionSource("Provider", "https://sub.example/a")}
		st.Directions = []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}, {Tag: "Mine", Type: "selector", AddOutbounds: []string{"direct-out"}}}
		st.Rules = []state.Rule{editRule("work", "proxy-out", 1000)}
		for i, p := range td.Presets {
			num := 2000 + i
			st.Rules = append(st.Rules, state.Rule{Kind: state.RuleKindPreset, Ref: p.ID, Enabled: true, Num: &num})
		}
		st.DNS.Servers = []state.DNSServer{{Kind: state.DNSServerKindUser, Tag: "mydns", Enabled: true, Body: map[string]interface{}{"type": "udp", "server": "192.0.2.53"}}}
		st.DNS.Rules = []state.DNSRule{{Kind: state.DNSRuleKindUser, Name: "lan", Enabled: true, Body: map[string]interface{}{"domain_suffix": []interface{}{"lan"}, "server": "mydns"}}}
		st.Mixins = []mixin.Mixin{{ID: "MIX", Name: "m", Enabled: true, Target: "log.level", Op: mixin.OpSet, Value: json.RawMessage(`"warn"`)}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	b := &parityBench{t: t, api: srv.Handler(), docs: map[string]map[string]bool{}}
	for _, r := range srv.HelpRoutes() {
		var doc struct{ Fields []struct{ Name string } }
		if len(r.Body) > 0 {
			if err := json.Unmarshal(r.Body, &doc); err != nil {
				t.Fatal(err)
			}
		}
		fields := map[string]bool{}
		for _, f := range doc.Fields {
			fields[f.Name] = true
		}
		b.docs[r.Method+" "+r.Path] = fields
	}
	return b
}

func TestEverySettingHasAPICall(t *testing.T) {
	td, err := template.LoadTemplateData(paths.Layout{App: paths.AppDir("../.."), Data: paths.DataDir(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	// Часть полей пресетов есть только у нового ядра: сверяются все.
	was := build.CoreVersionForTarget
	build.CoreVersionForTarget = func(template.TargetSpec) string { return "1.15.0-lx.1-rc.13" }
	t.Cleanup(func() { build.CoreVersionForTarget = was })
	b := newParityBench(t, td)

	t.Run("records", func(t *testing.T) {
		b.t = t
		calls, reasons := map[string]bool{}, map[string]string{}
		for _, row := range parityCalls {
			for _, rec := range strings.Fields(row.records) {
				calls[rec+"."+row.field] = false
			}
		}
		for _, row := range parityExceptions {
			for _, rec := range strings.Fields(row.records) {
				for _, field := range strings.Fields(row.fields) {
					key := rec + "." + field
					if _, twice := reasons[key]; twice {
						t.Errorf("parityExceptions: %s is listed twice", key)
					}
					if _, has := calls[key]; has {
						t.Errorf("%s is in parityCalls and in parityExceptions: leave one of them", key)
					}
					if reasons[key] = row.reason; row.reason == "" {
						t.Errorf("parityExceptions: %s has no reason", key)
					}
				}
			}
		}
		for _, rec := range parityRecords {
			for _, field := range recordFields(reflect.TypeOf(rec.typ)) {
				key, whole := rec.name+"."+field, fmt.Sprintf("%s: field %q of %T", rec.screen, field, rec.typ)
				if _, has := calls[key]; has {
					calls[key] = true
					continue // проверяется ниже, строкой таблицы
				}
				why := "the record has no command for its fields"
				if rec.api.call != "" {
					why = b.takes(apiCall{rec.api.call, joinPath(rec.api.path, field)}, "")
				}
				reason, excused := reasons[key]
				delete(reasons, key)
				switch {
				case why == "" && excused:
					t.Errorf("%s is now changed by %s: remove %q from parityExceptions (its reason was: %s)", whole, rec.api.call, key, reason)
				case why != "" && !excused:
					t.Errorf("%s cannot be changed through the Debug API (%s).\n"+
						"  A person changes it in a window — accept it in the handler of core/debugapi (%s) and name it in help_docs.go; under another name or by another command — add a line to parityCalls.\n"+
						"  Not a setting — add %q to parityExceptions with the reason.", whole, why, orNone(rec.api.call), key)
				}
			}
		}
		for key := range reasons {
			t.Errorf("parityExceptions: there is no field %s any more, remove it", key)
		}
		for key, found := range calls {
			if !found {
				t.Errorf("parityCalls: there is no field %s any more, remove it", key)
			}
		}
		for _, row := range parityCalls {
			if why := b.takes(row.api, row.good); why != "" {
				t.Errorf("parityCalls: %s.%s is not taken by %s %s: %s", row.records, row.field, row.api.call, row.api.path, why)
			}
		}
	})

	t.Run("template", func(t *testing.T) {
		b.t = t
		left := map[string]bool{}
		for name := range parityVarExceptions {
			left[name] = true
		}
		for name := range parityVarCalls {
			left[name] = true
		}
		// check — переменную name человек видит; taken — её меняет общий вызов.
		check := func(name, where, command string, taken bool) {
			reason, excused := parityVarExceptions[name]
			own, hasOwn := parityVarCalls[name]
			delete(left, name)
			switch {
			case taken && (excused || hasOwn):
				t.Errorf("%s: %q is changed by %s: remove it from parityVarExceptions and parityVarCalls (%s)", where, name, command, reason)
			case hasOwn:
				if why := b.takes(own, ""); why != "" {
					t.Errorf("parityVarCalls: %s is not taken by %s: %s", name, own.call, why)
				}
			case !taken && !excused:
				t.Errorf("%s: the template has the variable %q for the windows, and %s does not change it. Make it a field there (core/stateedit), or add it to parityVarCalls (another command) or to parityVarExceptions with the reason", where, name, command)
			}
		}
		visible := map[string]bool{}
		for _, target := range []string{template.TargetLocal, template.TargetRemote} {
			for _, goos := range []string{"darwin", "windows", "linux"} {
				list, _ := stateedit.NewVarsEditor(state.New(), td, nil, template.TargetSpec{Target: target, GOOS: goos, GOARCH: "amd64"}).List()
				for _, v := range list {
					visible[v.Name] = visible[v.Name] || v.Visible
				}
			}
		}
		// hidden — не служебная: её рисует другая вкладка, своим кодом.
		for _, v := range td.Vars {
			if !v.Separator && strings.ToLower(strings.TrimSpace(v.WizardUI)) != template.WizardUIInternal {
				check(v.Name, "Configurator → Settings, Target, DNS", "PATCH /state/vars", visible[v.Name])
			}
		}
		for _, p := range td.Presets {
			code, text := b.send("GET", "/state/rule?ref="+p.ID, "")
			var got struct {
				Preset struct{ Vars []struct{ Name string } }
			}
			if err := json.Unmarshal([]byte(text), &got); err != nil || code != 200 {
				t.Fatalf("GET /state/rule?ref=%s: %d %s", p.ID, code, text)
			}
			taken := map[string]bool{}
			for _, v := range got.Preset.Vars {
				taken[v.Name] = true
			}
			for i := range p.Vars {
				if v := &p.Vars[i]; !v.IsInternal() {
					check(p.ID+":"+v.Name, "Rules → "+p.ID, "PATCH /state/rule (vars)", taken[v.Name])
				}
			}
		}
		for name := range left {
			t.Errorf("parityVarExceptions, parityVarCalls: there is no variable %s any more, remove it", name)
		}
	})
}

func orNone(call string) string {
	if call == "" {
		return "it needs a command"
	}
	return call
}
