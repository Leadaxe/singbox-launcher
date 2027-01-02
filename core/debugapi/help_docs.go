// File help_docs.go — параметры и тела команд для полной справки.
//
// Модель не угадывает поля, а берёт их отсюда, поэтому каждое поле списано с
// обработчика: меняется разбор тела — меняется и запись здесь. Ключ —
// «МЕТОД путь» строки таблицы.
package debugapi

import "encoding/json"

func query(name string, required bool, description string) helpParam {
	return helpParam{Name: name, In: "query", Required: required, Description: description}
}

func must(name, typ, description string) helpField {
	return helpField{Name: name, Type: typ, Required: true, Description: description}
}

func may(name, typ, description string) helpField {
	return helpField{Name: name, Type: typ, Description: description}
}

func body(example string, fields ...helpField) *helpBody {
	return &helpBody{Fields: fields, Example: json.RawMessage(example)}
}

// savedNote — чем сохранённые состояния отличаются от снимков.
const savedNote = " Saved states are not the snapshots of /snapshots: they stay until deleted, a machine has its own, and they hold only the settings of the Configurator; a snapshot lives 24 hours, only on this computer, and returns the VPN, the chosen nodes and the User-Agent too."

var saveCurrentField = may("save_current_as", "string", "save the current settings under this name first; a taken name — 409 and nothing is changed")

// Поля записи правила — общие у добавления одного и замены списка.
var ruleRecordFields = []helpField{
	must("kind", "string", "inline — conditions written in body; srs — rule sets by URL in body.refs; preset — a ready preset of the template by ref"),
	may("name", "string", "display name (inline, srs)"),
	may("ref", "string", "preset id, only for kind=preset; the ids in use are in GET /state/rules"),
	may("num", "integer", "position: rules are applied by ascending num; omitted — after the user's other rules, a preset — at its place in the template"),
	may("body", "object", "inline and srs: one sing-box route rule as is. Conditions such as domain, domain_suffix, domain_keyword, ip_cidr, port, network, process_name; srs — refs: list of rule set URLs. Must carry outbound (tag of a Direction, a server, a chain, direct-out or block-out) or action (for example reject). An array of such objects is one rule of several parts"),
	may("vars", "object", "preset: values of its variables by name, strings; usually {\"outbound\":\"<tag>\"}"),
	may("srs_mode", "string", "srs and preset: local — the launcher downloads the rule sets, remote — the core does; omitted — the common setting"),
	may("update_interval_hours", "integer", "srs and preset: rule set update period; omitted — the common setting"),
	may("download_detour", "string", "srs and preset: outbound tag the rule sets are downloaded through"),
	may("dns", "object", "inline and srs, DNS for the traffic of the rule: enabled (boolean), serverTag (string), forceIpv4 (boolean), blockHttps (boolean), fixedIps (list of strings)"),
	may("resolve", "object", "inline and srs: {\"strategy\": \"prefer_ipv4\" | \"prefer_ipv6\" | \"ipv4_only\" | \"ipv6_only\"}"),
}

func withEnabled(defaultText string, fields []helpField) []helpField {
	return append([]helpField{may("enabled", "boolean", defaultText)}, fields...)
}

const (
	defaultTrue  = "default true"
	defaultFalse = "default false here: send true for a working record"
	rebuiltNote  = " The local config.json is rebuilt after the save: config_rebuilt true, or false with config_rebuild_error — the edit itself is saved then, do not repeat it. The running core keeps the old config until it is restarted."
	coreNote     = " The change is shown to the core of this computer before the save: 422 with its words when it would reject the whole config that it accepted before."
	coreOnNote   = " Switching on is shown to the core of this computer before the save: 422 with its words when it would reject the config."
	noRebuild    = " config.json is not rebuilt: follow with POST /action/rebuild-config."
	circleNote   = " 422 — the path would come back to where it starts; the reason names every step of the circle, nothing is saved; also for a folder or a subscription shown as one group that would go straight through that group or its -auto and leave it without servers; by way of a Direction or another group that has this group it is saved, and warnings in the answer says what becomes of the group: tell the user; also for a folder or a subscription sent through a Direction that has no servers apart from it; also when a chain would drop out of the config because its server or group is already used by another chain."
	detourNote   = " 422 also for a detour to a chain, to a target that is off or not in the config, and for one that leaves the main Direction without servers."
	schemaNote   = " 409 with schema_found — the state file was written by a newer launcher."
)

// Общее у команд «включить и выключить» и у удалений с заменой.
const (
	usedByNote = "Links to it stay. Answers {ok, changed, …} with the record; its used_by names what still leads to it: rules with such a target do not work while it is off." + circleNote
	movedNote  = "Answers {ok, deleted: {tag, moved?: {target, refs}, links_removed, directions_updated, dangling}}: rules, the default route and DNS servers that led to it go to target; dangling lists what still names it. To keep it, switch it off instead."
)

// Настройки сервера — PATCH /state/servers.
var serverSettings = []helpField{
	may("allow_local", "boolean", "WireGuard, OpenVPN, OpenConnect: devices behind the tunnel may open connections to this device"),
	may("allow_lan", "boolean", "the same servers: and to the private networks behind it"),
	may("allow_gateway", "boolean", "the same servers: and go anywhere through this device"),
	may("own_routes", "boolean", "the same servers: only the networks the tunnel announces go to it"),
	may("skip_tailscale_presets", "boolean", "Tailscale: its presets add no rules for this server"),
	may("disable_taildrop_commands", "boolean", "Tailscale: true — do not accept the clipboard and links from own devices"),
	may("disable_taildrop_autosave", "boolean", "Tailscale: true — do not save received files to Downloads"),
	may("taildrop_double_copy", "object or null", "Tailscale: the device a double copy is sent to, {\"peer_id\": \"…\", \"peer_name\": \"…\"}; null — to none"),
	may("exit_node", "string or null", "Tailscale: the device the traffic leaves through, its address or name; null — none"),
	may("warp_profile", "boolean or null", "WARP over WireGuard: true — the official WARP format (the core key profile: cloudflare), it connects the way the Cloudflare app does; false — off, also when the body has the key; null — as in the body, and without the key there off. Needs core 1.15.0-lx.1-rc.15 or newer. If a single WARP does not connect, set false. WARP over another WARP connects but opens no pages: in some cities Cloudflare does not answer a WARP that comes through a WARP. Then set true on both servers: it helped where this was tested, not promised everywhere. On core 1.14 use a lower server that is not WARP"),
	may("server", "string", "Cloudflare WARP, WireGuard and MASQUE: another address, an IP or a name without a port, or a block of GET /warp/servers such as 162.159.198.0/24 — a random address of it is written and returned; everything else in the server stays. The known ones and the NAT64 gateways: GET /warp/servers. Behind a gateway WARP exits in the country of the gateway; it is reached over IPv6 only: without IPv6 on the network set detour to another WARP server, all traffic then goes through the free public gateway"),
	may("port", "number", "Cloudflare WARP: another port, alone or with server"),
	may("vhttp", "string or null", "Cloudflare WARP over MASQUE, the HTTP version of the tunnel: auto or null — HTTP/3 first, HTTP/2 if it does not connect; h3 — only HTTP/3, over UDP; h2 — only HTTP/2, over TCP, for a network that blocks UDP; not together with handshake_detour. An address may have only one of the versions, see http in GET /warp/servers: with the other one the server does not connect. The present one: GET /warp/servers?tag="),
	may("handshake_detour_mode", "string or null", "Cloudflare WARP over MASQUE, how the tunnel is opened through the jump server (handshake_detour): auto or null — first over UDP of that server, and if that does not work, through a temporary HTTP/2 tunnel; h3 — over UDP only: without UDP through the jump server the WARP server does not open; h2 — through the temporary tunnel at once, a jump server with TCP only is enough. An address of WARP that has only HTTP/3 needs a jump server with UDP, so not h2. Needs core 1.15.0-lx.1-rc.19 or newer where the config runs; on an older one it is kept in the server and does nothing, a warning says so. In the server it is record.body.handshake_detour_mode, absent — auto"),
	may("direct_via_detour", "boolean or null", "Tailscale with a detour: true — direct connections between devices go through the detour server too, so the devices do not see the address of this computer; slower, and the detour server must carry UDP; false or null — they bypass it, only the sign-in and the relays go through the detour. Refused next to listen_port or relay_server_port and when the body has its own wireguard_dialer.detour. Needs core 1.15.0-lx.1-rc.12 or newer and a detour: without them it is saved, and warnings says it has no effect"),
}

// Поля папки и подписки — PATCH /state/folders и /state/subscriptions.
var containerFields = []helpField{
	may("name", "string", "not used by another folder or subscription; for a subscription null — the name the provider sends"),
	may("tag_prefix", "string or null", "added before the names of its servers"),
	may("tag_postfix", "string or null", "added after the names of its servers"),
	may("replace", "object or null", "the group its servers are folded into: mode (manual — a list to choose from, auto — picks by itself, both), tag (the name of the group; left out — made from the prefix), auto ({mode: fastest | balancer | hold | failover, url, interval, tolerance, …}). Only the keys sent are changed; auto too is merged by fields and checked as strategy of PATCH /state/groups, null inside it — the usual value; null — not folded. The name of the group is a target: outbound of a rule, detour of a DNS server"),
	may("detour", "object or null", "what its servers connect through: {\"tag\": \"…\", \"folder\": \"…\"} (folder is optional); null — directly"),
}

// sourceTargetNote — папка или подписка целиком как цель.
const sourceTargetNote = " rule_target — the name to put into outbound of a rule or detour of a DNS server when it is meant as a whole; null — it is not one group: send make_group {method, path, body} first, the rule with the tag from its body may go in the same batch; null without make_group — it is off, has no servers that are on, or the name of its group is taken."

const relocateNote = " affected — where links were changed, dangling — rules and settings that still name the old one and need fixing: only rules, DNS servers, detours, chains and groups can name a server of a folder. 422 — a taken name, no such folder, a node of a subscription: copy it instead."

const containerNote = " Only the fields sent are changed, null brings back the default. A new name of the group is followed by rules, the default Direction, chains, detours and DNS servers; affected lists where links were changed. 422 names the field: a taken name or address, a tag of the group used by something else; a tag <Direction>-auto is saved, and warnings says what it changes. With replace null the rules, the default route and DNS servers that led to the group go to target, moved: {target, refs} names them."

var (
	enabledBody     = body(`{"enabled":false}`, must("enabled", "boolean", "true — on, false — off"))
	dnsRuleKeyQuery = query("key", true, "key of the rule from GET /state/dns/rules, or its name")
	ruleQuery       = []helpParam{
		query("num", false, "num of the rule from GET /state/rules"),
		query("name", false, "name of an inline or srs rule"),
		query("ref", false, "preset id of a preset rule"),
	}
	foldTargetQuery = query("target", false, "only when the group named in replace goes away: where rules, the default route and DNS servers that led to it go, a Direction that is on or direct-out; omitted — the main Direction")
	targetQuery     = query("target", false, "where rules, the default route and DNS servers that led to it go: a Direction that is on or direct-out; omitted — the main Direction")
)

// Инструменты /diagnostics/* — у этого компьютера и у машины одни.
const (
	ruleSetsDoc = "Which rule sets of the settings hold a domain or an IP, and whose they are. In a set does not mean that the rule fires: POST /diagnostics/route tells that. {outcome, target, kind: domain | ip, matches: [{rule_set, updated_at, matched_by: domain | ip, ip, conditional (the set also asks for a port, a protocol or an app), rules: [{name, enabled, action, direction}]}], checked, not_checked: [{rule_set, reason: not_downloaded | unreadable, rules}], dns_error (only the name was looked for, the addresses were not checked), error}. Reads the downloaded files; the addresses of a domain are asked only for sets with networks that do not hold the name, and never past a VPN that is on; dns_error — they were not looked for."
	routeDoc    = "Where an address would go and by which rule, without opening it. First choice for «why does it go past the VPN, through that server»; does it open at all — POST /assistant/check-url. {outcome, dns: {server, rule, addresses, error}, rule: {index (place in the core config, not in the list of rules), text, action, final (no rule fits)}, rule_set (the set the rule fired by), rule_sets (all that hold the address; null — the core does not tell, use rule-sets), route: {direction, exit, direct, blocked}, path: [{tag, type}] down to the server, findings (rule_not_evaluated: reason: rule), error, advice}."
	exitsDoc    = "Through which servers a site opens: by the servers of a group, 3 at once, and with direct: true or the VPN off also directly. The choice of the group stays. {outcome, url, direction, complete, direct, results: [{exit, outcome, failed_stage, error, http_status, elapsed_ms}] the opened first, summary: {total, checked, opened, refused, failed, not_checked}, not_checked, error, advice}. direct with outcome not_asked — it was not tried, this is not a failure. refused — reached, but the site does not open: http_status 403, 407, 429, 451 (it refuses this address, try another server) or 5xx (its own server fails, another exit does not help); outcome of such a result is ok."
	machineDiag = "502 — the machine is unreachable."
)

var (
	targetBody = body(`{"target":"youtube.com"}`, must("target", "string", "domain, IP or address of a site"))
	dnsBody    = body(`{"name":"youtube.com"}`,
		must("name", "string", "domain; an IP — its reverse name"),
		may("types", "list of strings", "A, AAAA, CNAME, MX, TXT, NS, SOA, HTTPS, CAA; default all"),
		may("server", "string", "https://…, tls://name, IP or IP:port; default https://1.1.1.1/dns-query"),
		may("system", "boolean", "ask the DNS of this computer even when that goes past the VPN and the provider sees the name; default false. true — only when the person asks to compare with the network without the VPN"))
	routeBody = body(`{"url":"youtube.com"}`,
		must("url", "string", "example.com, example.com:8443 or https://…"),
		may("app", "string", "path of the program, for rules by program"),
		may("source_ip", "string", "address of a device behind the router"),
		may("udp", "boolean", "UDP (calls, games) instead of TCP"))
	exitsBody = body(`{"url":"chatgpt.com"}`,
		must("url", "string", "site to open"),
		may("direction", "string", "tag of the group; default the selected one"),
		may("exits", "list of strings", "only these servers"),
		may("limit", "integer", "servers, 1-100, default 20"),
		may("wait", "integer", "seconds, 1-60, default 25; what is not ready by then is in not_checked"),
		may("direct", "boolean", "with the VPN on also open the site past it: the provider sees its name; default false. true — only when the person asks to compare with the network without the VPN"))
)

func nodeQuery(what string, required bool) []helpParam {
	return []helpParam{
		query("tag", required, "tag of the "+what),
		query("folder", false, "id or name of its folder; omitted — a root "+what),
	}
}

const (
	groupMembersDoc = "the whole list in order: {\"type\":\"node\",\"tag\":\"…\"} — a separate server, a chain, another group or direct-out; {\"type\":\"node\",\"folder_id\":\"…\",\"tag\":\"…\"} — a server of a folder or a subscription, its own tag without the prefix; {\"type\":\"direction\",\"tag\":\"…\"} — a Direction or its -auto; {\"type\":\"folder\" or \"subscription\",\"folder_id\":\"…\",\"filter\":\"NL|DE\",\"invert\":false} — all its servers, or those whose name fits the regular expression (invert — does not fit); /NL|DE/i and !/NL|DE/i are taken too and saved in this form; no tag here. The same folder may stand twice with different filters."
	groupRefusals   = " 422 with field, for example {\"error\": \"members[1]: \\\"NL\\\" is switched off: switch it on first. Nothing was changed\", \"field\": \"members[1]\"}: an empty list, a target that is gone or off, a member twice, a taken tag, a wrong value. 422 with field members — the group would lead back to itself; the reason names every step of the circle. 400 — an unknown field."
)

// autoSelectDoc — поля автовыбора: strategy группы и auto Направления.
const autoSelectDoc = "how the server is picked; merged by fields, null — back to the value of a new group. mode: failover — the first live one in the order of members, fastest — the lowest delay, hold — stays until it fails, balancer — connections are spread over the best ones. url, interval (\"3m\"), idle_timeout — of the check; tolerance — ms, only for fastest; interrupt_exist_connections — boolean. Only for balancer: pool — how many of the best, default 3; pool_tolerance — ms; sticky_hash — what keeps a connection on its server: process, domain, base_domain, source_ip, dest_ip, dest_port, several joined with |, [] — off. \"@urltest_interval\" and the like — the value of the common setting."

var groupStrategyField = may("strategy", "object", autoSelectDoc)

const directionRefusals = " 422 with field and the reason, nothing is saved: a taken tag (a name <Direction>-auto belongs to the auto-select of that Direction even while it is off; when something saved earlier has it, auto is refused until that is renamed), a wrong regular expression (one that is already there does not prevent other changes), an option that is a server, is not known or stands below this Direction in the list, filters or preferredDefault that fit only a server of a folder shown as one group, or a circle — the reason names every step of it. 400 — an unknown field."

var directionBodyFields = []helpField{
	may("filters", "object", "which servers it takes: {\"tag\": \"/NL|DE/i\"} — name fits the regular expression, \"!/NL|DE/i\" — all the others, without slashes — exactly this name. The name is the one in the config, with the prefix of the subscription. {\"tag\": null} — every server. Other keys (label, host, scheme, comment, flow) narrow it further; keys not sent stay"),
	may("preferredDefault", "object", "the server chosen at the start, the same form as filters; the first that fits. Only for type selector"),
	may("addOutbounds", "array", "what is offered besides servers, the whole list in its order: direct-out, block-out, Directions above it in the list, the name of a folder shown as one server. [] — nothing. A server is not put here: use filters"),
	may("auto", "object", "auto-select: a paired group <tag>-auto of the same servers, offered first. null — off; {} — on with the usual settings (mode fastest). Otherwise "+autoSelectDoc),
	may("options", "object", "keys written to the group as they are, merged by keys, null removes one: interrupt_exist_connections (boolean), default (a name)"),
	may("type", "string", "selector — chosen by hand (the usual one) or urltest"),
	may("comment", "string", "note"),
}

const (
	chainHopsDoc  = "the whole list in order, the hop nearest to this computer first, at least two: {\"tag\":\"…\"} — a separate server, a Direction, a group or direct-out; {\"folder_id\":\"…\",\"tag\":\"…\"} — a server of a folder or a subscription, its own tag without the prefix. Another chain — only as the first hop."
	chainRefusals = " 422 with field, for example {\"error\": \"hops[1]: \\\"NL\\\" is switched off: switch it on first. Nothing was changed\", \"field\": \"hops[1]\"}: fewer than two hops, a hop twice, the chain itself, a target that is gone or off, a chain not as the first hop, a taken tag, a circle — the reason names every step, a server or a group that another chain already uses. Such a chain would not work, and the core could refuse the whole config. 400 — an unknown field."
)

var chainOptionFields = []helpField{
	may("interrupt_exist_connections", "boolean", "when a hop is switched, break the live connections; false — they finish on the old route"),
	may("rewrite", "object", "options of servers changed inside the chain, from the second hop on: {\"<sing-box type>\": {\"<option>\": value}}; null as a value removes the option. Replaces the whole object; null — no changes. detour cannot be changed."),
}

var switchFields = []helpField{
	must("group", "string", "tag of a selector group (a Direction)"),
	must("name", "string", "tag of the member to select, exactly as listed"),
}

var windowQuery = []helpParam{
	query("duration", false, "how long to collect, Go duration, default 3s, at most 60s"),
	query("max", false, "stop after this many events, default 200, at most 5000"),
}

var rawRESTBody = body(`{"method":"GET","path":"/admin/status"}`,
	must("method", "string", "GET, POST, PUT, DELETE, PATCH or HEAD"),
	must("path", "string", "path of the service's admin REST, starts with /"),
	may("body", "any JSON", "JSON body; not together with body_base64"),
	may("body_base64", "string", "binary body in base64"),
	may("content_type", "string", "default application/json for body, application/octet-stream for body_base64"),
)

var rawGRPCBody = body(`{"method":"/daemon.StartedService/GetGroups","request":{}}`,
	must("method", "string", "full method name from GET /grpc/methods"),
	may("request", "object", "request message in proto JSON"),
	may("timeout", "string", "unary call deadline, Go duration, default 15s, at most 60s"),
	may("duration", "string", "collection window of a stream, Go duration, default 5s, at most 60s"),
	may("max_events", "integer", "stop a stream after this many events, default 100, at most 5000"),
)

const rawRESTAnswer = " Answers 200 with {status, content_type, body | body_base64}: status is what the service answered."
const rawGRPCAnswer = " A unary call answers {method, kind, response}, a stream — {method, kind, events, truncated}; client and bidirectional streams → 501."

var pairFields = []helpField{
	must("invite", "string", "single-use invite addr#fingerprint#code printed by the service"),
	may("secret", "string", "secret of the service, if it is set"),
}

// nodeStateNote — поля состояния узла, одни во всех списках.
const nodeStateNote = " enabled — is it really on: the thing itself and its folder or subscription; off_by — what is off: server (itself), source (the folder or the subscription), both; off_reason — why it was switched off not by the person: the words of the core that rejected it or of the parser. in_config — is it in the last built config: true, false, null (there is no built config); config_tag — its name in the config and in the lists of exits, when it differs from tag; not_in_config_because — why one that is on is not there. config_stale true — the settings were changed after that build, so in_config is about the settings before the change; false — the config is built from the present settings; null — there is no built config."

const exitsNote = " exit_count and exits_from: how many exits it offers and who said so — core (the running core) or config (the last built config, when the core does not run or did not answer); null and an empty exits_from — not known: there is no built config or the Direction is not in it. 0 is only a real zero."

var endpointDocs = map[string]endpointDoc{
	"GET /help": {
		Query: []helpParam{query("format", false, "json — full reference; absent — the short list")},
	},
	"GET /version": {Description: "Versions: launcher, singbox (core), api."},
	"GET /state": {
		Description: "Is the core of this computer running, and through what: running, active_proxy (empty — the VPN is off or the list is not loaded yet, see GET /assistant/overview), selected_group, singbox_version, subs_last_updated_unix.",
	},
	"GET /proxies": {
		Description: "Members of the group selected on the Servers tab (selected_group in GET /state) of this computer's core: Name (tag to use in other calls), DisplayName, ClashType, Delay (ms, 0 — not measured, -1 — failed), Now (what a nested group has selected). For other Directions see GET /assistant/overview.",
	},
	"GET /debug/snapshot": {
		Description: "Everything for a bug report in one JSON: files (state.json, config.json, template and cache as objects), missing, errors. Large: prefer narrower reads.",
	},
	"POST /debug/notify": {
		Body: body(`{"title":"Test","body":"Hello"}`,
			may("title", "string", "default singbox-launcher"),
			may("body", "string", "default Test notification from the debug API")),
	},
	"POST /debug/ui/overlays/clear": {
		Description: "Unfreezes a launcher window that ignores clicks because of a stale overlay. Also closes any dialog or popup that is open. Answers {ok, removed}.",
	},

	"POST /action/update-subs": {
		Description: "Downloads every subscription again and rebuilds config.json. Waits for the end of the download and the build. Answers {ok, refreshed, failed}: refreshed — how many were updated, failed — [{id, name, error}], those that were not and kept their old nodes; check it, ok is true when at least one was updated. 500 {error, refreshed, failed} when none could be refreshed or the config was not built. The running core keeps the old config until it is restarted.",
	},
	"POST /action/start": {
		Description: "Starts the core. already_running true — it was on before the call: nothing was started and a changed config is not applied, use POST /action/reconnect; already_connecting — a start was on its way, the call joined it. With wait: connected and waited_ms when the VPN is up, 504 {error:{code:\"not_connected\",message},state,reason,waited_ms} when it is not. Without wait: classic engine waits up to 60 s, 500 — not started, with the reason; service engine answers at once, check GET /state. On the classic engine a password prompt of the system may appear.",
		Query:       []helpParam{query("wait", false, "seconds, 1..60: answer when the VPN is up")},
	},
	"POST /action/reconnect": {
		Description: "Stops the core and starts it again on the saved settings: this is how changes begin to work. A stopped core is started. With wait: connected and waited_ms when the VPN is up anew, 504 {error:{code:\"not_connected\",message},state,reason,waited_ms} when it is not; without wait answers at once. On the classic engine a password prompt of the system may appear.",
		Query:       []helpParam{query("wait", false, "seconds, 1..60: answer when the VPN is up anew")},
	},
	"POST /action/stop": {
		Description: "Stops the core: the VPN goes down and every connection through it is dropped. If this conversation itself goes through the VPN, it may be interrupted. Answers when the core has stopped: already_stopped (it was off before the call), waited_ms; waits up to 10 s, 504 {error:{code:\"not_stopped\",message},state,waited_ms} — not yet, the stop may go on. Start again with POST /action/start.",
		Query:       []helpParam{query("wait", false, "seconds, 1..60, instead of 10")},
	},
	"POST /action/ping-all": {
		Description: "Measures the delay of every node of the group shown above the servers, like the Test button there. Results appear in GET /proxies (Delay).",
	},
	"POST /action/rebuild-config": {
		Description: "Builds config.json from the saved state if it changed; does not restart the core. {\"ok\":true} — built or nothing to do; 500 with config_rebuilt false — the build failed or the core rejected the new config, the previous file stays.",
	},

	"GET /snapshots": {
		Description: "Snapshots of the settings of this computer: name, saved_at, expires_at, vpn_up, size_bytes. The launcher deletes a snapshot 24 hours after it was taken. ai_step and ai_start belong to the AI chat: they can be restored, not made or deleted.",
	},
	"POST /snapshots": {
		Description: "Takes a snapshot of this computer: the whole saved state, the subscription User-Agent, the chosen nodes, VPN on or off. config.json and rule set files are not in it: a restore builds them again. 201 with the list; 409 — the name is taken. Remote machines are not in it.",
		Body: body(`{"name":"before_test"}`,
			must("name", "string", "up to 50 characters: A-Z, a-z, 0-9, - and _")),
	},
	"POST /snapshots/{snapshot}/restore": {
		Description: "Puts the settings back as in the snapshot and rebuilds config.json; everything changed after it is lost. The snapshot stays. {ok, restored, vpn_up, vpn_error?}: vpn_up — was the VPN on in the snapshot; vpn_error — the settings are back but something else is not, with the reason. Service engine: the VPN returns to what it was, up to 60 s. Classic engine: the VPN is not started, stopped or restarted, the system may ask for a password. Not returned: changes on remote machines, files sent, cleared traffic.",
	},
	"DELETE /snapshots/{snapshot}": {
		Description: "Deletes a snapshot; answers with the list. 409 for ai_step and ai_start.",
	},

	"GET /state/saved": {
		Description: "Saved states: the settings kept under a name, as in Save State and Load State of the Configurator. {\"saved\": [{name, comment, created_at, updated_at}], \"current\": {comment, created_at, updated_at} or null}, newest first." + savedNote,
	},
	"POST /state/saved": {
		Description: "Saves the current settings under a name; they stay as they are. 201 with the list. 409 — the name is taken; 404 — there are no settings yet." + savedNote + schemaNote,
		Body: body(`{"name":"home","comment":"before the move"}`,
			must("name", "string", "up to 50 characters: A-Z, a-z, 0-9, - and _"),
			may("comment", "string", "shown in the list"),
			may("overwrite", "boolean", "true — replace the state saved under this name; it is lost")),
	},
	"DELETE /state/saved": {
		Description: "Deletes a saved state for good; the current settings stay. Answers with the list.",
		Query:       []helpParam{query("name", true, "name from GET /state/saved")},
	},
	"POST /state/saved/load": {
		Description: "Replaces ALL the settings — servers, subscriptions, Directions, rules, DNS, fields of the tabs — with a saved state. The current ones are lost unless save_current_as is sent. Answers {ok, loaded, saved_as?, config_rebuilt}." + savedNote + rebuiltNote + schemaNote,
		Body: body(`{"name":"home","save_current_as":"before_home"}`,
			must("name", "string", "name from GET /state/saved"),
			saveCurrentField),
	},
	"POST /state/new": {
		Description: "Replaces ALL the settings with the ones a new Configurator starts with: Directions, rules and DNS of the template, no servers, no subscriptions, no WARP registrations. The current ones are lost unless save_current_as is sent. Answers {ok, saved_as?, config_rebuilt}; until a server is added the config is not built, config_rebuild_error says so." + rebuiltNote + schemaNote,
		Body:        body(`{"save_current_as":"before_new"}`, saveCurrentField),
	},
	"POST /state/copy-from": {
		Description: "Clone from: replaces ALL the settings with a copy of the ones of a machine or of this computer. What belongs to the hardware stays its own: the outbound interface, gateway mode and its LAN interfaces, address and secret of the Clash API. The settings that were here are saved first, their name is in saved_as; POST /state/saved/load brings them back. Answers {ok, copied: {subscriptions, servers, chains, directions, rules, vars}, not_copied: [what the other side had of its hardware], saved_as?, config_rebuilt}. 404 — nothing is saved there yet." + rebuiltNote + schemaNote,
		Body: body(`{"from":"local"}`,
			must("from", "string", "local — this computer, or the id of a machine from GET /remote/machines"),
			may("save_current_as", "string", "name for the settings that were here; omitted — before-clone-<date>")),
	},

	"GET /state/full": {
		Description: "The whole saved state: sources (servers, folders, subscriptions, chains with their nodes), directions, rules, dns, vars. Large and contains keys: prefer the reads of one kind: /state/servers, /state/folders, /state/subscriptions, /state/chains, /state/groups, /state/directions, /state/rules, /state/dns/servers, /state/dns/rules.",
	},
	"GET /state/rules": {
		Description: "{\"rules\":[…]} — routing rules in the order they are applied: kind, name or ref, enabled, num, body, vars. DELETE and PATCH use the same records. With brief=1 — one line for each: {num, name or ref, kind, enabled, goes_to: [tags, reject, drop or the action of the rule], dns: it has a DNS part}; a ready rule that chooses no target has an empty goes_to. Start with brief=1 and read one rule with GET /state/rule.",
		Query:       []helpParam{query("brief", false, "1 — short lines instead of whole records")},
	},
	"POST /state/rules": {
		Description: "Adds one routing rule. Answers {ok, num, diff_summary}. Order matters: the first matching rule wins, lower num goes first. 422 with field — the same checks as PATCH /state/rule: a taken name, no conditions, an outbound, a DNS server or a rule set file that does not exist (an unknown outbound lists the known ones), a field a ready rule does not have. Unknown keys of the record are ignored. For all the servers of a folder or a subscription outbound is its rule_target from GET /assistant/overview (sources), not a Direction around it." + rebuiltNote + schemaNote,
		Body: body(`{"kind":"inline","name":"YouTube","body":{"domain_suffix":["youtube.com","googlevideo.com"],"outbound":"proxy-out"}}`,
			withEnabled(defaultTrue, ruleRecordFields)...),
	},
	"PATCH /state/rules": {
		Description: "Replaces the whole rule list or appends to it. With mode replace every rule left out of the list is lost: read GET /state/rules first and send all of them back. To change one rule use PATCH /state/rule, to move it — POST /state/rules/move, to add or delete one — POST or DELETE, to switch one off — PATCH /state/rules/enabled. Answers {ok, diff_summary}. 422 — a rule with an outbound that does not exist or without a target, field rules[i].body.outbound; one that stood in the list before does not get in the way. A new rule is checked as by POST /state/rules: its name is free, it has a condition; field rules[i].…" + noRebuild + schemaNote,
		Body: body(`{"mode":"append","rules":[{"kind":"inline","name":"Work","enabled":true,"body":{"domain_suffix":["corp.example"],"outbound":"direct-out"}}]}`,
			must("mode", "string", "replace or append"),
			must("rules", "array of rule records", "the same record as in POST /state/rules (kind, name, ref, num, body, vars, …), but enabled is false when omitted")),
	},
	"DELETE /state/rules": {
		Description: "Deletes exactly one rule; exactly one of the parameters is required. Answers {ok, deleted, diff_summary}. 404 — no such rule, 409 with nums — several match, repeat with num; a fixed preset at the head of the list → 422." + rebuiltNote,
		Query: []helpParam{
			query("num", false, "num of the rule from GET /state/rules"),
			query("name", false, "name of an inline or srs rule"),
			query("ref", false, "preset id of a preset rule"),
		},
	},

	"GET /state/dns": {
		Description: "The dns section: servers (kind template | preset | user, tag or ref, enabled, body), rules (kind preset | user, enabled, body), template_catalog; final, strategy, default_domain_resolver — the values the config is built with: the choice of the person or the default of the template.",
	},
	"PATCH /state/dns": {
		Description: "Replaces the lists of the dns section: a server or a rule left out is lost. final, strategy and default_domain_resolver stay when left out. Send back what GET /state/dns returned with your edits, template_catalog included. For one server use POST, PATCH, DELETE of /state/dns/servers, for one rule — POST and DELETE of /state/dns/rules and PATCH /state/dns/rule, to switch one off — PATCH …/enabled. Both servers and rules must be present, else 422. A new final or default_domain_resolver must be a DNS server that is on, a new strategy and variables of template servers — of their values; what stood before stays. Answers {ok, changed, diff_summary}; changed false — nothing differs, nothing is written." + noRebuild + schemaNote,
		Body: body(`{"final":"cf-doh","servers":[{"kind":"user","tag":"cf-doh","enabled":true,"body":{"type":"https","server":"1.1.1.1"}}],"rules":[]}`,
			must("servers", "array of DNS server records", "kind (template, preset or user), enabled (false when omitted), tag or ref, body for user, vars only for template"),
			must("rules", "array of DNS rule records", "kind (preset or user), enabled (false when omitted), ref for preset, body — a sing-box DNS rule — for user"),
			may("final", "string", "tag of the default DNS server; empty — back to the default of the template"),
			may("strategy", "string", "sing-box DNS strategy, for example prefer_ipv4; empty — not set"),
			may("default_domain_resolver", "string", "tag of the server that resolves the addresses of the nodes; empty — back to the default of the template"),
			may("template_catalog", "array of strings", "send as received: without it every template server comes back")),
	},
	"POST /state/dns/servers": {
		Description: "Adds a DNS server. Answers {ok, tag, diff_summary}. 422: the tag is taken, detour is unknown, kind is not user." + rebuiltNote + schemaNote,
		Body: body(`{"tag":"cf-doh","body":{"type":"https","server":"1.1.1.1"}}`,
			must("body", "object", "sing-box DNS server: type (udp, tcp, tls, https, quic, h3, local, …), server, server_port, detour (known outbound tag)"),
			must("tag", "string", "name of the server; may be given as body.tag instead"),
			may("kind", "string", "only user"),
			may("enabled", "boolean", defaultTrue)),
	},
	"DELETE /state/dns/servers": {
		Description: "Deletes a DNS server, your own or one of the template; a template one comes back with POST /state/dns/servers/template. Answers {ok, deleted: {tag, moved?: {target, refs}}}. 409 with conflicts [{kind, name}] — it is in use and nothing is deleted: repeat with target to move everything that uses it. 422 — one the template requires, or a preset one: switch that off instead." + rebuiltNote,
		Query: []helpParam{
			query("tag", true, "tag of the server"),
			query("target", false, "tag of the DNS server that takes its place; it must be on"),
		},
	},
	"GET /state/dns/rules": {
		Description: "{\"rules\":[{key, index, kind, name, enabled, record}], \"text\": \"…\"} — every DNS rule in the order it is applied. key is its address for /state/dns/rule, …/enabled, …/move and DELETE: it depends only on what the rule says, so it stays the same when other rules move, and changes when the rule itself or the name of its server does. text — only the user's rules, as in the Configurator.",
	},
	"PATCH /state/dns/rules": {
		Description: "Replaces all DNS rules of the user; preset rules stay. Empty text deletes them all. Answers {ok, changed, diff_summary}. For one rule use POST, DELETE or PATCH /state/dns/rule." + noRebuild + schemaNote,
		Body: body(`{"text":"{\"rules\":[{\"domain_suffix\":[\"corp.example\"],\"server\":\"cf-doh\"}]}"}`,
			must("text", "string", "JSON as text: {\"rules\":[…]}, an array of sing-box DNS rules or one rule")),
	},
	"POST /state/dns/rules": {
		Description: "Appends one DNS rule. Answers {ok, index, key, diff_summary}." + rebuiltNote + schemaNote,
		Body: body(`{"rule":{"domain_suffix":["corp.example"],"server":"cf-doh"}}`,
			must("rule", "object", "one sing-box DNS rule with server (tag of a DNS server) or action")),
	},
	"DELETE /state/dns/rules": {
		Description: "Deletes one DNS rule of the user; exactly one of the parameters. Answers {ok, deleted, diff_summary}. 422 — a preset rule: switch it off with PATCH /state/dns/rules/enabled; 404 — no such rule." + rebuiltNote,
		Query: []helpParam{
			query("key", false, "key of the rule from GET /state/dns/rules, or its name"),
			query("index", false, "position in rules of GET /state/dns, from 0; shifts after every edit, prefer key"),
		},
	},

	"GET /state/mixins": {
		Description: "{\"mixins\":[{id, name, enabled, target, op, value}]} in the order they are applied; with id — {\"mixin\": {…}}. A mixin is one edit of the finished config, applied as the last step of every build, after the presets and the nodes. target — a path, empty for the root: route.rules, outbounds[0], outbounds[type=vless], route.rules[action=resolve,strategy=ipv4_only]; it names every match, not the first one, and = on a list field means contains.",
		Query:       []helpParam{query("id", false, "one mixin")},
	},
	"POST /state/mixins": {
		Description: "Adds a mixin to the end of the list. Answers {ok, mixin}. The path syntax, op and value are checked here (422); whether the path matches is known only at the build: a mixin that cannot be applied stops it, config.json stays as it was and the reason comes in config_rebuild_error. Check it with GET /state/mixins/preview." + rebuiltNote + schemaNote,
		Body:        body(`{"name":"DNS listener","target":"inbounds","op":"append","value":{"type":"direct","tag":"dns-in","listen":"127.0.0.1","listen_port":5354}}`, mixinFields(must)...),
	},
	"PATCH /state/mixins": {
		Description: "Changes one mixin; only the fields sent are changed, value is replaced as a whole. Answers {ok, mixin}." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("id", true, "id of the mixin")},
		Body:        body(`{"enabled":false}`, mixinFields(may)...),
	},
	"DELETE /state/mixins": {
		Description: "Deletes one mixin. Answers {ok, deleted}." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("id", true, "id of the mixin")},
	},
	"POST /state/mixins/reorder": {
		Description: "Sets the order in which mixins are applied. Answers {ok, order}." + rebuiltNote + schemaNote,
		Body: body(`{"order":["01J…","01K…"]}`,
			must("order", "array", "ids of all the mixins, each exactly once")),
	},
	"GET /state/mixins/preview": {
		Description: "{id, matches, issue, fragment: {parent_path, rows: [{marker, text, value}]}} — what the mixin does to the config with the enabled mixins above it applied; a switched off one too. marker: + added, ~ changed, - removed. issue — why it cannot be applied. Builds the config in memory, nothing is written.",
		Query:       []helpParam{query("id", true, "id of the mixin")},
	},

	"PATCH /state/rules/enabled": {
		Description: "Switches one rule on or off; exactly one of the parameters. The rest of the rule stays. Answers {ok, changed, rule}; a preset also adds or removes its DNS records and Directions. 409 with nums — several match, repeat with num; 422 — the fixed preset at the head of the list is always on." + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("num", false, "num of the rule from GET /state/rules"),
			query("name", false, "name of an inline or srs rule"),
			query("ref", false, "preset id of a preset rule"),
		},
		Body: enabledBody,
	},
	"GET /state/rule": {
		Description: "{rule: the saved record, can_move, preset (only for a ready rule): {title, always_on, rule_sets, dns_rule, vars: [{name, title, type, value, default, options, off_because}]}}. preset.vars — every field of the window of the rule; rule.vars holds only those that differ from the default. options — the only values it takes. off_because — the field does nothing until another one is on. rule_sets — srs_mode, update_interval_hours and download_detour apply. dns_rule — its DNS part is switched with PATCH /state/dns/rules/enabled?key=<dns_rule>. Exactly one of the parameters; 409 with nums — several match.",
		Query:       ruleQuery,
	},
	"PATCH /state/rule": {
		Description: "Changes one routing rule; only the fields sent are changed, the rest of the rule and the other rules stay. null — back to the default. Answers {ok, changed, rule}. A rule read with GET may be sent back; its kind, ref, id and num must stay. 422 with field: an outbound, a DNS server or a rule set file that does not exist, no conditions, a taken name; for a ready rule — a field its window does not have or a value not in options. 404 — no such rule, 409 with nums — several match. New rule sets are not downloaded by this call." + rebuiltNote + schemaNote,
		Query:       ruleQuery,
		Body: body(`{"body":{"domain_suffix":["youtube.com","ytimg.com"],"outbound":"proxy-out"}}`,
			may("name", "string", "new name; only your own rule (inline, srs)"),
			may("enabled", "boolean", "switch on or off; the fixed preset at the head of the list is always on"),
			may("body", "object", "inline and srs: conditions and target, merged into the body key by key; a list is replaced whole, null removes a key. outbound takes the place of action and the other way round: {\"action\":\"reject\"} blocks. Rule sets — refs. A list of objects replaces the whole body: a rule of several parts, and the only form for a rule that already has them"),
			may("vars", "object", "ready rule: its fields by name from preset.vars of GET /state/rule, strings, for example {\"outbound\":\"direct-out\"}; the fields not sent stay. A rule of several parts: only outbound, the Direction of the parts with \"@outbound\""),
			may("dns", "object", "inline and srs, DNS for the domains of the rule, merged field by field: enabled with serverTag — a DNS server of its own (it must be on), or fixedIps — these addresses as the answer, one takes the place of the other; blockHttps (boolean) — no ECH"),
			may("resolve", "object", "inline and srs, IP version: {\"strategy\": \"prefer_ipv4\" | \"prefer_ipv6\" | \"ipv4_only\" | \"ipv6_only\" | null}"),
			may("srs_mode", "string", "a rule with rule sets: local — the launcher downloads them, remote — the core does; null — the common setting"),
			may("update_interval_hours", "integer", "a rule with rule sets: update period, 0 — never, null — the common setting"),
			may("download_detour", "string", "a rule with rule sets: outbound tag they are downloaded through, null — the common setting")),
	},
	"POST /state/rules/move": {
		Description: "Moves one routing rule: the first matching rule wins. Answers {ok, changed, order: [{num, name or ref}]}: num of the moved rule and of some neighbours is new. 422 — a preset fixed at the head of the list; no rule stands above it. If such a preset has the field move_enabled, set it to \"true\" with PATCH /state/rule first." + rebuiltNote + schemaNote,
		Body: body(`{"rule":"YouTube","after":null}`,
			must("rule", "integer or string", "num of the rule from GET /state/rules, the name of your own rule or the id (ref) of a preset"),
			must("after", "integer, string or null", "the rule it goes right after, the same way; null — to the first place it may take")),
	},
	"POST /state/rules/convert": {
		Description: "Turns a ready rule into your own rules on its place in the list: they can be edited freely, but updates of the template no longer reach them. Answers {ok, converted: {preset, rules, not_carried}}: not_carried — what the ready rule also gave and the new rules do not (its DNS servers and rules, a node filter). With dry_run=1 nothing is written, the answer is the same: show it to the person first. 422 — a rule that cannot be converted, with the reason." + rebuiltNote + schemaNote,
		Query:       append([]helpParam{query("dry_run", false, "1 — only show what would come out")}, ruleQuery...),
	},
	"POST /state/rules/import/preview": {
		Description: "What a rules link would add; nothing is written. {plan, rules, dns_servers, dns_rules: [{index, name, added_as (its name is taken here), skipped (why it is not transferred), warnings (a missing Direction or DNS server: the rule comes switched off or without its DNS option), record}]}. Then POST /state/rules/import with the same link and this plan. 422 with field link — the link is damaged, the file cannot be downloaded or is not a rules file.",
		Body:        body(`{"link":"https://example.com/rules.json"}`, must("link", "string", "lxbox://rules/… from L×Box or the launcher, or the https address of a rules file")),
	},
	"POST /state/rules/import": {
		Description: "Adds the rules of a link after your other rules, as the preview showed. Answers {ok, added: {rules, dns_servers, dns_rules}}. 409 — the file or the settings changed since the preview: ask for it again. New rule sets are not downloaded by this call." + rebuiltNote + schemaNote,
		Body: body(`{"link":"https://example.com/rules.json","plan":"0a1b2c3d4e5f6071","pick":{"rules":[0,2]}}`,
			must("link", "string", "the same link as in the preview"),
			must("plan", "string", "plan from POST /state/rules/import/preview"),
			may("pick", "object", "index lists of the records to add: rules, dns_servers, dns_rules; a list left out — all that are not skipped, [] — none")),
	},
	"GET /state/dns/servers/template": {
		Description: "{\"servers\":[{tag, title, listed}]} — the DNS servers the template offers; listed false — it was deleted from the list and can be brought back.",
	},
	"POST /state/dns/servers/template": {
		Description: "Brings deleted DNS servers of the template back with its defaults. Answers {ok, changed, servers}. With copy true a server that is in the list is added as your own copy, <tag>_2. 422 — no such server in the template, or it is in the list and copy is not sent." + rebuiltNote + schemaNote,
		Body: body(`{"tags":["cloudflare_udp"]}`,
			may("tags", "list of strings", "tags from GET /state/dns/servers/template; either tags or all"),
			may("all", "boolean", "true — every one that is not in the list"),
			may("copy", "boolean", "true — a listed one is added as your own copy")),
	},
	"GET /state/dns/servers": {
		Description: "{\"servers\":[{tag, index, kind, enabled, required, off_by, used_by: [{kind, name}], turn_off_needs_target, record}]} in the order of the list; with tag — {\"server\": {…}}. enabled — is it really on; off_by: server (itself), source (the preset rule that brings it is off), both. used_by — what needs the server: final, default_domain_resolver, dns_rule (key), rule, group, server, preset. turn_off_needs_target true — switching it off needs ?target=.",
		Query:       []helpParam{query("tag", false, "one server; a preset server is <preset>:<tag>")},
	},
	"PATCH /state/dns/servers": {
		Description: "Changes one DNS server; only the fields sent are changed, the other records stay. record of GET is accepted back; kind and ref must be the same. Answers {ok, changed, server, moved?, also_enabled?}. 422: body or a new tag of a template or preset server, an unknown variable or a value it does not take, an unknown detour or a taken tag. 409 with conflicts — enabled false for a server in use without target." + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("tag", true, "tag of the server"),
			query("target", false, "with enabled false: the DNS server that takes its place"),
		},
		Body: body(`{"body":{"server":"1.0.0.1","detour":null}}`,
			may("body", "object", "only kind user: merged into the body key by key, null removes a key"),
			may("vars", "object", "only kind template: values of its variables, strings; null — back to the default"),
			may("tag", "string", "only kind user: new name, everything that uses the server follows"),
			may("enabled", "boolean", "switch on or off")),
	},
	"PATCH /state/dns/servers/enabled": {
		Description: "Switches one DNS server on or off, of any kind. Answers {ok, changed, server, moved?: {target, refs}, also_enabled?}. A group switches its members on with it (also_enabled). 409 with conflicts [{kind, name}] — the server is in use: repeat with target to move everything that uses it; 409 without conflicts — required by the template, always on." + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("tag", true, "tag of the server; a preset server is <preset>:<tag>"),
			query("target", false, "only when switching off: tag of the DNS server that takes its place; it must be on"),
		},
		Body: enabledBody,
	},
	"GET /state/dns/rule": {
		Description: "{\"rule\": {key, index, kind, name, enabled, record}}.",
		Query:       []helpParam{dnsRuleKeyQuery},
	},
	"PATCH /state/dns/rule": {
		Description: "Changes one DNS rule; only the fields sent are changed, the other rules stay. record of GET is accepted back; kind, id and ref must be the same. Answers {ok, changed, rule}: its key is new after name or body changed. 422: name or body of a preset rule, a server that does not exist or is off." + rebuiltNote + schemaNote,
		Query:       []helpParam{dnsRuleKeyQuery},
		Body: body(`{"body":{"server":"cf-doh"}}`,
			may("body", "object", "merged into the sing-box DNS rule key by key, null removes a key"),
			may("name", "string", "name of the rule"),
			may("enabled", "boolean", "switch on or off")),
	},
	"PATCH /state/dns/rules/enabled": {
		Description: "Switches one DNS rule on or off, a preset one too; exactly one of the parameters. Answers {ok, changed, rule}." + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("key", false, "key of the rule from GET /state/dns/rules, or its name"),
			query("index", false, "position in rules of GET /state/dns, from 0"),
		},
		Body: enabledBody,
	},
	"POST /state/dns/rules/move": {
		Description: "Moves one DNS rule: the first matching rule wins. Answers {ok, changed, order: [key]}." + rebuiltNote + schemaNote,
		Body: body(`{"rule":"user:0a1b2c3d4e","after":null}`,
			must("rule", "string", "key of the rule from GET /state/dns/rules"),
			must("after", "string or null", "key of the rule it goes right after; null — to the first place")),
	},

	"GET /state/vars": {
		Description: "{\"vars\":[{name, title, section, tab, type, value, effective, default, options: [{value, title}], other_values_allowed, visible, enabled, why}], warning} — the fields of the Settings, Target and DNS tabs: TUN, the local proxy, IPv6, MTU, TLS fragmentation, sniff guard, URLTest, rule sets, Clash API, DNS cache and so on. value — the saved choice, null — not chosen; effective — what the config is built with; default — for this computer or machine. tab — Settings, Target (a machine only) or DNS. visible false — there is no such field here, enabled false — it cannot be changed now; why says the reason. Types: bool, int, text, interface, secret, outbound (tag), text_list (one string, an item per line). With name — {var} with its tooltip, and for a field with a Direction or a DNS server also the tags to choose from. warning — neither TUN nor the local proxy is on.",
		Query:       []helpParam{query("name", false, "one field")},
	},
	"PATCH /state/vars": {
		Description: "Changes fields of the Settings, Target and DNS tabs, all or nothing. Values are strings as in GET /state/vars, null returns the default (a secret gets a new random value). Answers {ok, changed, vars, also_changed, now_enabled, now_disabled, warning}: also_changed — other fields whose value changed with these, now_disabled — fields that stopped working. A field with enabled false can be changed in the same request that makes it available: {\"tun\":\"true\",\"tun_mtu\":\"1400\"}. 422 names the field in field (vars.<name>): no such setting, a value outside its list, not a number, not available now or not on this system. Addresses and times of a connected machine are not checked beforehand. On a Mac tun cannot be switched off while the VPN of this computer works. log_level here does not restart the core, PATCH /state/log-level does." + rebuiltNote + schemaNote,
		Body: body(`{"vars":{"tun_mtu":"1400","strict_route":null}}`,
			must("vars", "object", "name of a field → its new value, a string, or null for the default")),
	},

	"GET /state/subscriptions": {
		Description: "{\"subscriptions\":[{id, name, url, enabled, nodes, nodes_enabled, tag_prefix, tag_postfix, replace, update_interval_hours, detour, identity, relays_in_directions, import_rules, import_rules_enabled, last_status, last_success_at, last_error, rule_target, make_group}]}. With subscription — {subscription, nodes: [{tag, kind, type, enabled, off_by, off_reason, in_config, config_tag, not_in_config_because}], record, config_stale}. nodes_enabled counts the nodes switched on themselves, also when the whole subscription is off." + sourceTargetNote + nodeStateNote + " One node is switched off with PATCH /state/servers/enabled?tag=<tag>&folder=<id of the subscription>.",
		Query:       []helpParam{query("subscription", false, "id or name of one subscription")},
	},
	"POST /state/subscriptions": {
		Description: "Adds a subscription. Answers {ok, subscription}. It has no nodes yet: download them with POST /state/subscriptions/refresh. 422: not an http(s) address, the address is already there, the name is taken." + rebuiltNote + schemaNote,
		Body: body(`{"url":"https://provider.example/sub/abc","name":"Provider"}`,
			must("url", "string", "address of the subscription"),
			may("name", "string", "own name; omitted — the one the provider sends"),
			may("tag_prefix", "string", "added before the tags of its nodes; omitted — from the #name of the address, else a number"),
			may("update_interval_hours", "integer", "own update period; omitted — the common one"),
			may("enabled", "boolean", defaultTrue)),
	},
	"PATCH /state/subscriptions": {
		Description: "Changes a subscription, a new address too: its nodes and the other settings stay. Answers {ok, changed, subscription, affected, warnings?}. A new address, interval, identity and import rules act from the next update: POST /state/subscriptions/refresh." + containerNote + circleNote + rebuiltNote + schemaNote,
		Query:       []helpParam{query("subscription", true, "id or name of the subscription"), foldTargetQuery},
		Body: body(`{"update_interval_hours":6}`, append([]helpField{
			may("url", "string", "new address, http or https"),
			may("update_interval_hours", "integer or null", "own update period; null or 0 — the common one"),
			may("identity", "object or null", "how the provider sees this subscription: user_agent, hwid (strings), send_hwid, hash_device_model (booleans). Only the keys sent are changed; null for a key or for the whole — as in the common settings"),
			may("relays_in_directions", "boolean", "offer the relays of the provider in Directions"),
			may("import_rules", "array or null", "replaces the list of import rules, the records are as in GET /state/subscriptions; warnings names those that do nothing"),
			may("import_rules_enabled", "boolean", "are the import rules applied"),
		}, containerFields...)...),
	},
	"POST /state/subscriptions/refresh": {
		Description: "Downloads one subscription again, a switched off one too, and takes its nodes into the settings; the others are not touched. Answers {ok, changed, subscription, added, removed, config_rebuilt}: added and removed — tags of the nodes that came and went, changed false — the provider sent the same. Without wait it answers when the download is over. 502 {error, subscription} — not downloaded, with the reason; the previous nodes stay. 504 {error: {code: \"still_loading\", message}} — the time of wait is over, the download goes on: read GET /state/subscriptions?subscription= later. 409 — the subscription was deleted, switched off or got another address meanwhile." + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("subscription", true, "id or name of the subscription"),
			query("wait", false, "seconds, 1..60: answer not later than that"),
		},
	},
	"DELETE /state/subscriptions": {
		Description: "Deletes a subscription with all its nodes and the links to them. Answers {ok, deleted: {id, name, nodes_removed, links_removed, directions_updated, moved?: {target, refs}, dangling}}; moved — what led to its group and goes to target now, dangling lists what still names it and needs fixing. Its address is lost. To keep it, switch it off instead." + rebuiltNote,
		Query:       []helpParam{query("subscription", true, "id or name of the subscription"), foldTargetQuery},
	},
	"PATCH /state/subscriptions/enabled": {
		Description: "Switches a subscription on or off; off — none of its nodes is in the config. Answers {ok, changed, subscription}." + circleNote + " Servers in it that the core does not accept stay off, the others work: core_rejected [{tag, reason}]." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("subscription", true, "id or name of the subscription")},
		Body:        enabledBody,
	},

	"GET /state/chains": {
		Description: "{\"chains\":[{tag, enabled, folder_id, folder, hops: [{tag, folder_id}], interrupt_exist_connections, rewrite, warnings, used_by: [{kind, name}], in_config}], config_stale} — saved chains, the hop nearest to this computer first. hops, interrupt_exist_connections and rewrite have the form that POST and PATCH take. warnings — why the chain will not get into the config, or its path is not the one shown. With tag — {chain, record}. How a chain works in the running core: GET /chains." + nodeStateNote,
		Query:       nodeQuery("chain", false),
	},
	"POST /state/chains": {
		Description: "Adds a chain: traffic goes through its hops one after another, the site sees the address of the last one. Answers {ok, changed, chain}. It is offered in Directions like a separate server; a rule reaches it through a Direction." + chainRefusals + rebuiltNote + schemaNote,
		Body: body(`{"tag":"Two hops","hops":[{"tag":"NL"},{"folder_id":"01J…","tag":"de-1"}]}`,
			append([]helpField{must("tag", "string", "name of the chain"), must("hops", "array", chainHopsDoc), may("enabled", "boolean", defaultTrue)}, chainOptionFields...)...),
	},
	"PATCH /state/chains": {
		Description: "Changes one chain; only the fields sent are changed. Answers {ok, changed, chain}. A new tag: rules, other chains, Directions, groups and everything else that led to the chain follow it." + chainRefusals + rebuiltNote + schemaNote,
		Query:       nodeQuery("chain", true),
		Body: body(`{"hops":[{"tag":"FI"},{"tag":"NL"}],"interrupt_exist_connections":true}`,
			append([]helpField{may("tag", "string", "new name"), may("hops", "array", chainHopsDoc+" Replaces the whole list: read it first"), may("enabled", "boolean", "switch on or off")}, chainOptionFields...)...),
	},
	"DELETE /state/chains": {
		Description: "Deletes a chain and the links to it. " + movedNote + rebuiltNote,
		Query:       append(nodeQuery("chain", true), targetQuery),
	},
	"PATCH /state/chains/enabled": {
		Description: "Switches a chain on or off. " + usedByNote + rebuiltNote + schemaNote,
		Query:       nodeQuery("chain", true),
		Body:        enabledBody,
	},
	"GET /state/groups": {
		Description: "{\"groups\":[{tag, enabled, folder_id, folder, group_type, members: [{type, folder_id, tag, filter, invert}], strategy, broken_members, used_by: [{kind, name}], in_config}], config_stale} — groups that pick one of their servers; not Directions and not DNS groups. members and strategy have the form that POST and PATCH take; the order of members counts in mode failover. No sticky_hash in mode balancer — it is off. broken_members: [{…the member, reason}] — members that will not get into the config: the target is gone, switched off, or the filter cannot be read. With tag — {group, record}. A folder or a subscription shown as one group is here too, with replaces: {kind, id, name, mode: manual | auto | both, servers} and without members and in_config: its tag is a target like any other; change it with replace of PATCH /state/folders or /state/subscriptions." + nodeStateNote,
		Query:       nodeQuery("group", false),
	},
	"POST /state/groups": {
		Description: "Adds an auto group: one name in place of several servers, the core picks a server by itself. Answers {ok, changed, group, note?}. First look for a ready one in GET /state/groups: a folder or a subscription shown as one group (replaces) is a target itself; note names it when the new group has the same servers. It is offered in Directions like a separate server; a rule and a DNS server may lead to it directly. Fields of strategy that are not sent are those of a new group in the Configurator: mode failover, the rest from the common settings." + groupRefusals + rebuiltNote + schemaNote,
		Body: body(`{"tag":"Backup path","members":[{"type":"node","tag":"NL"},{"type":"node","folder_id":"01J…","tag":"de-1"},{"type":"subscription","folder_id":"01K…","filter":"DE|NL"}],"strategy":{"mode":"failover","interval":"3m"}}`,
			append([]helpField{must("tag", "string", "name of the group"), must("members", "array", groupMembersDoc), may("enabled", "boolean", defaultTrue)}, groupStrategyField)...),
	},
	"PATCH /state/groups": {
		Description: "Changes one auto group; only the fields sent are changed. Answers {ok, changed, group}. A new tag: rules, chains, Directions, other groups and everything else that led to the group follow it. A group of a folder or of a subscription is not changed here (422)." + groupRefusals + rebuiltNote + schemaNote,
		Query:       nodeQuery("group", true),
		Body: body(`{"strategy":{"mode":"balancer","pool":2,"interval":null}}`,
			append([]helpField{may("tag", "string", "new name"), may("members", "array", groupMembersDoc+" Replaces the whole list: read it first"), may("enabled", "boolean", "switch on or off")}, groupStrategyField)...),
	},
	"DELETE /state/groups": {
		Description: "Deletes an auto group and the links to it; its servers stay. " + movedNote + rebuiltNote,
		Query:       append(nodeQuery("group", true), targetQuery),
	},
	"PATCH /state/groups/enabled": {
		Description: "Switches an auto group on or off. " + usedByNote + rebuiltNote + schemaNote,
		Query:       nodeQuery("group", true),
		Body:        enabledBody,
	},

	"GET /state/directions": {
		Description: "{\"directions\":[{tag, enabled, type, source, preset, main, auto, include, changed_fields, warnings, used_by: [{kind, name}], exit_count, exits_from, exits}], config_stale} — source: own, template or preset. include — only what is offered besides servers; exits — the names of all the exits as the config has them, not more than 50, with tag not more than 1000: compare their number with exit_count. With tag — {direction, body}: body is what the config is built from, its fields are the ones PATCH takes. changed_fields — what the person changed over the template or the preset. warnings — which settings do not work: an expression that cannot be read, a server of a folder shown as one group; or that a Direction in use has no servers left and where its traffic goes." + exitsNote + " For a machine the exits are always from the config built for it here. What a Direction has selected now: GET /assistant/overview.",
		Query:       []helpParam{query("tag", false, "one Direction")},
	},
	"POST /state/directions": {
		Description: "Adds a Direction to the end of the list. Answers {ok, changed, direction, body}. Fields that are not sent are those of a new Direction in the Configurator: every server, no extra options, no auto-select." + directionRefusals + rebuiltNote + schemaNote,
		Body: body(`{"tag":"Streaming","filters":{"tag":"/NL|DE/i"},"addOutbounds":["direct-out"],"auto":{"mode":"fastest","interval":"5m"}}`,
			append([]helpField{may("tag", "string", "name; without it the first free vpn-N"), may("enabled", "boolean", defaultTrue)}, directionBodyFields...)...),
	},
	"PATCH /state/directions": {
		Description: "Changes one Direction; only the fields sent are changed, a field sent as null goes back to the template or the preset, for a Direction of your own — to the value of a new one (auto: null switches auto-select off). Answers {ok, changed, direction, body, affected}; body has the same fields with their present values and can be sent back as it is (required, ref and disabled in it are not changed here), a value that is already there is not checked again; changed_fields of direction — what was changed over the template. A new tag: rules, chains, groups, DNS servers, other Directions follow it, affected names them. 422 also for a new tag of a Direction of the template or of a preset. 409 — the main one or the only one that is on cannot be switched off." + directionRefusals + rebuiltNote + schemaNote,
		Query:       []helpParam{query("tag", true, "tag of the Direction")},
		Body: body(`{"filters":{"tag":"!/RU/i"},"auto":{"mode":"balancer","pool":2}}`,
			append([]helpField{may("tag", "string", "new name, only for a Direction of your own"), may("enabled", "boolean", "switch on or off"),
				may("reset", "boolean", "true — first drop all the changes made over the template or the preset, as Reset does; the other fields of the same request are applied after")}, directionBodyFields...)...),
	},
	"DELETE /state/directions": {
		Description: "Deletes a Direction and its -auto group. " + movedNote + " 409 — the main one, one required by the template, one that a preset rule brings, or the only one that is on." + rebuiltNote,
		Query:       []helpParam{query("tag", true, "tag of the Direction"), targetQuery},
	},
	"PATCH /state/directions/enabled": {
		Description: "Switches a Direction on or off. " + usedByNote + " 409 — the main one or the only one that is on cannot be switched off." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("tag", true, "tag of the Direction")},
		Body:        enabledBody,
	},

	"PATCH /state/servers/enabled": {
		Description: "Switches one server on or off: a root one, a member of a folder or a node of a subscription. " + usedByNote + " 422 — the record could not be parsed and cannot be switched on." + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("tag", true, "tag of the server"),
			query("folder", false, "id or name of its folder or subscription; omitted — a root server"),
		},
		Body: enabledBody,
	},
	"POST /state/servers/copy": {
		Description: "Copies one server; its link and key are not needed and are not in the answer. The copy is the next row, off; a node of a subscription is copied as a single root server. Answers 201 {ok, from, tag, folder?, enabled: false}: tag — name of the copy, folder — id of the folder it is in. Switch it on with PATCH /state/servers/enabled. 409 — the name is taken. A copy of a WireGuard server works at the same time as the original only if the provider allows two sessions of one key." + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("tag", true, "tag of the server"),
			query("folder", false, "id or name of its folder or subscription; omitted — a root server"),
		},
		Body: body(`{"name":"NL spare"}`,
			may("name", "string", "name of the copy; omitted — \"X #2\""),
			may("to", "string or null", "put the copy in another place: id or name of a folder, null — out of folders. Such a copy is on when the original is, and keeps its name if it is free")),
	},
	"POST /state/folders/copy": {
		Description: "Copies a folder with its servers; no links or keys in the answer. The copy is the next row, off; links between its servers lead to the copies, chains and showing the folder as one node are not copied. Answers 201 {ok, from, folder, name, tag_prefix, servers, enabled: false}: folder — id of the copy, servers — how many were copied. Switch it on with PATCH /state/folders/enabled. 409 — the name or the prefix is taken; 422 — it is a subscription." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("folder", true, "id or name of the folder")},
		Body: body(`{"name":"Work spare","tag_prefix":"W2 "}`,
			may("name", "string", "name of the copy; omitted — \"X #2\""),
			may("tag_prefix", "string", "added before the tags of its servers; omitted — the prefix of the original with \"#2\"")),
	},
	"PATCH /state/folders/enabled": {
		Description: "Switches a folder on or off; off — none of its servers is in the config. Answers {ok, changed, folder}." + circleNote + " Servers in it that the core does not accept stay off, the others work: core_rejected [{tag, reason}]." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("folder", true, "id or name of the folder")},
		Body:        enabledBody,
	},
	"GET /state/servers": {
		Description: "{\"servers\":[{tag, kind, type, enabled, off_by, off_reason, folder_id, folder, in_config, config_tag, not_in_config_because, detour, handshake_detour and the settings of PATCH /state/servers that are on}], config_stale} — servers added one by one and members of folders; with all=1 also the nodes of subscriptions and separate chains and groups; with tag — {server, record, editable, config_stale}: record.body — the content of the server, record.origin.raw — the link, .conf or JSON it was made from, editable.fields — the fields of its body known to the app: [{path, type, values, required, min, max, when}]; editable.note — a change of a subscription node lasts until the subscription is updated." + nodeStateNote,
		Query: []helpParam{
			query("all", false, "1 — with the nodes of subscriptions, chains and groups"),
			query("tag", false, "one server"),
			query("folder", false, "id or name of its folder or subscription; omitted — a root server"),
		},
	},
	"POST /state/servers": {
		Description: "Adds servers from text. Answers {ok, added: [{tag, folder_id, type, warnings, detour, handshake_detour}], skipped: [{line, tag, reason}], links_removed?: [{tag, field, target}]}; links_removed — detour or handshake_detour in the JSON that named a server the text does not have: the server is added without it; nothing added is 200 with an empty added. A subscription URL is not added here (reason subscription_url): POST /state/subscriptions. A plain http(s)://host:port or with a login is a proxy when it goes to a folder or when every one of several lines is such; for a single one in the root write proxy-http:// or proxy-https://." + circleNote + detourNote + " A server that the core of this computer does not accept is not added: it is in skipped with its words, the others are added." + rebuiltNote + schemaNote,
		Body: body(`{"input":"vless://UUID@host.example:443?security=reality&sni=example.com&pbk=KEY&sid=ab#My%20node"}`,
			must("input", "string", "share links one per line; or the text of a WireGuard/AmneziaWG .conf, one OpenVPN .ovpn, vpn://, or sing-box JSON (an outbound, an array, a document with outbounds)"),
			may("folder", "string", "id or name of an existing folder; omitted — the root"),
			may("tag", "string", "name of the server, only when the input has exactly one"),
			may("detour", "object", "connect to the added servers through another one: {\"tag\": \"…\", \"folder\": \"…\"}; folder — id or name of the folder or subscription the target is in, omitted — a root name")),
	},
	"POST /state/servers/move": {
		Description: "Moves one server, chain or group of yours to a folder or, with null, out of folders. Its settings and state go with it, and the links follow. Answers {ok, changed, from, tag, folder?, affected, dangling}: tag — its name in the new place (a taken one gets \"#2\")." + relocateNote + circleNote + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("tag", true, "tag of the server"),
			query("folder", false, "id or name of the folder it is in; omitted — out of folders"),
		},
		Body: body(`{"to":"Work"}`, must("to", "string or null", "id or name of the folder to put it in; null — out of folders")),
	},
	"POST /state/folders/fill": {
		Description: "Puts the nodes of a subscription into a folder of yours, as it was last updated. Repeat it to refresh the folder: servers are matched by tag, their switch, detour and order stay, and one that is gone at the provider stays in the folder. Answers {ok, changed, folder, added, warnings?}. 422 — no such subscription or it has no nodes yet." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("folder", true, "id or name of the folder")},
		Body:        body(`{"subscription":"Provider"}`, must("subscription", "string", "id or name of the subscription")),
	},
	"PATCH /state/servers": {
		Description: "Renames a server (tag, sent alone): the links follow; answers {ok, changed, server, previous, affected, dangling}." + relocateNote + " Or sets or clears the server that this one is connected through (detour) or the jump server a WARP server over MASQUE is opened through (handshake_detour); one of the two per request, without other fields, and a server has only one of them. Or changes what is inside the server without deleting it: its name, place, detour, switches and links stay. body — fields of record.body over the present ones: an object is merged, a list (peers) is replaced whole, null removes a field; this covers the address, port, keys, TLS, transport, AmneziaWG (jc, jmin, jmax, ip, id, ib; null on every one of them turns it off) and the role in Tailscale (advertise_exit_node, exit_node, accept_routes, disable_taildrop: advertise_exit_node true removes exit_node). body with replace_body true — the whole body, saved as sent. raw — a new share link, .conf, .ovpn or JSON: the body is made from it again; the same raw again drops the edits made since. The name in a link is not taken. After an edit of body the link is not kept, record.origin.raw becomes the body. Answers {ok, changed, server, warnings?, removed?, raw_extras_dropped?}: warnings — what the app thinks of the new body, removed — other fields the rules of the app took out with this change, raw_extras_dropped — parts of a document that do not belong to the server were not kept. 422 — a value does not suit, the reason names it; 409 — another type of server (vless → trojan), unless force is true. A node of a subscription: the change lasts until its next update. Other fields are settings of the server: send only those to change, answers {ok, changed, server, warnings?}; null — off; warnings — saved, but it will not work, and why. 422 for a setting this kind of server does not have. handshake_detour: the tunnel is opened through the jump server, then the traffic goes directly, and websites see the country of the jump server; needs core 1.15.0-lx.1-rc.10 or newer where the config runs. Before moving to the direct line core 1.15.0-lx.1-rc.14 and newer can make a full handshake with WARP on it (the warm-up): body {\"handshake_detour_warmup\": \"auto\"} — with and without it in turn, the default, the same as null; true — on every connect, for a tunnel that opens and then goes silent, needs core 1.15.0-lx.1-rc.18 or newer, on an older one it is auto; false — never. An older core does not get this setting. How the tunnel is opened through the jump server is handshake_detour_mode. Answers {ok, server: {tag, folder_id, detour or handshake_detour, previous, warning}}; warning — it is saved, but the tunnel will not open until this is fixed. 422 for handshake_detour also: not a WARP server, an older or unknown core, HTTP/2, an IPv6 address, a target that is off, a chain, or one whose traffic can go directly or be blocked." + circleNote + detourNote + rebuiltNote + schemaNote,
		Query: []helpParam{
			query("tag", true, "tag of the server"),
			query("folder", false, "id or name of its folder; omitted — a root server. For detour, handshake_detour, body and raw also a subscription"),
		},
		Body: body(`{"detour":{"tag":"hop"}}`, append([]helpField{
			may("tag", "string", "new name of the server"),
			may("detour", "object or null", "{\"tag\": \"…\", \"folder\": \"…\"} sets (folder is optional), null clears"),
			may("handshake_detour", "object or null", "the jump server, the same form as detour. A Direction with Direct next to servers is accepted: while Direct is selected in it, WARP exits in the country of the person; a new choice takes effect the next time WARP opens"),
			may("body", "object", "fields of the body to change, for example {\"server\": \"new.example\", \"tls\": {\"server_name\": \"www.example.com\"}}; sent without other settings"),
			may("replace_body", "boolean", "with body: true — it is the whole new body, not a change of some fields"),
			may("raw", "string", "instead of body: a new share link, the text of a .conf or .ovpn, or JSON of the server"),
			may("force", "boolean", "with body or raw: true — the type of the server may change"),
		}, serverSettings...)...),
	},
	"DELETE /state/servers": {
		Description: "Deletes one server and the links to it. Answers {ok, deleted: {tag, folder_id, links_removed, directions_updated, dangling}}; dangling lists rules and settings that still name it and need fixing. Its keys are lost: keep the link if it may be needed." + rebuiltNote,
		Query: []helpParam{
			query("tag", true, "tag of the server"),
			query("folder", false, "id or name of its folder; omitted — a root server"),
		},
	},
	"GET /state/folders": {
		Description: "{\"folders\":[{id, name, enabled, nodes, replace, tag_prefix, tag_postfix, detour, rule_target, make_group}]} — nodes is the number of members, replace — the tag of the folder shown as one node. With folder — {folder, record}: record.replace is the whole group." + sourceTargetNote,
		Query:       []helpParam{query("folder", false, "id or name of one folder")},
	},
	"PATCH /state/folders": {
		Description: "Changes a folder. Answers {ok, changed, folder, affected}; one marked (choose a new target) lost its server." + containerNote + " A new prefix or postfix changes the names of its servers in the config: rules and DNS servers follow, a name that is taken gets #2." + circleNote + rebuiltNote + schemaNote,
		Query:       []helpParam{query("folder", true, "id or name of the folder"), foldTargetQuery},
		Body:        body(`{"tag_prefix":"home:"}`, containerFields...),
	},
	"POST /state/folders/reorder": {
		Description: "Sets the order of the members of a folder. Answers {ok, changed, order}." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("folder", true, "id or name of the folder")},
		Body: body(`{"order":["DE","NL"]}`,
			must("order", "array", "tags of all its members, each exactly once: GET /state/servers")),
	},
	"GET /state/sources": {
		Description: "{\"sources\":[{id, kind (server, folder, subscription, chain, auto, unsupported), name, enabled}]} — the Sources tab in its order.",
	},
	"POST /state/sources/reorder": {
		Description: "Sets the order of the Sources tab: also the order of the servers in the lists. Answers {ok, changed, order}." + rebuiltNote + schemaNote,
		Body: body(`{"order":["01J…","01K…"]}`,
			must("order", "array", "ids of all the sources, each exactly once: GET /state/sources")),
	},
	"POST /state/directions/reorder": {
		Description: "Sets the order of Directions. Answers {ok, changed, order}." + rebuiltNote + schemaNote,
		Body: body(`{"order":["proxy-out","work"]}`,
			must("order", "array", "tags of all the Directions, each exactly once: GET /state/directions")),
	},
	"POST /state/directions/restore": {
		Description: "Brings back deleted Directions of the template, to the end of the list; the others stay as they are. Answers {ok, changed, restored: [tag], skipped?: [{tag, reason}]}: skipped — those whose auto-select name is taken. 422 — this one is not deleted, is not from the template or, asked for by tag, has its auto-select name taken." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("tag", false, "only this one; omitted — all of them")},
	},
	"GET /state/route": {
		Description: "{final, choices}: final — the Default direction, where traffic without a rule goes; choices — what it can be.",
	},
	"PATCH /state/route": {
		Description: "Sets the Default direction. Answers {ok, changed, final}. 422 lists the choices." + rebuiltNote + schemaNote,
		Body: body(`{"final":"proxy-out"}`,
			must("final", "string or null", "one of choices of GET /state/route; the one already in effect — changed false; null — back to the template")),
	},
	"POST /state/rules/update-sets": {
		Description: "Downloads all the rule sets of the rules again, not waiting for their period. Waits for the end. Answers {ok, total, added (the file was missing), updated, failed: [{url, error}]}: a set that failed keeps its previous file; one without a file stays out of the config with its rule. The sets of a machine reach it with its next deploy." + rebuiltNote,
	},
	"POST /state/dns/cache/clear": {
		Description: "Drops the cached DNS answers of the running core, those kept after a restart too. The connection stays up. 409 with the reason — the core is off, too old or without the needed API; for a machine — it is not connected.",
	},
	"PATCH /state/servers/certificate": {
		Description: "Fixes the certificate of an OpenConnect server of yours; exactly one field. Answers {ok, changed, server}. The running core uses it after a restart." + rebuiltNote + schemaNote,
		Query:       nodeQuery("server", true),
		Body: body(`{"pin":"pin-sha256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}`,
			may("trust_pem", "string", "a certificate in PEM to trust, added to the trusted ones; the checks stay on"),
			may("pin", "string", "pin-sha256:… of the certificate of the server: only this key is accepted; insecure is removed"),
			may("server_name", "string", "the name the certificate is issued to"),
			may("insecure", "boolean", "only true: do not check the certificate at all. Anyone on the way can read the traffic: offer it last")),
	},
	"POST /state/folders": {
		Description: "Creates an empty folder at the end of the list. Answers {ok, folder: {id, name, enabled, nodes}}. Fill it with POST /state/servers and its folder field. A taken name → 422." + rebuiltNote + schemaNote,
		Body: body(`{"name":"Work"}`,
			must("name", "string", "not used by another folder or subscription"),
			may("enabled", "boolean", defaultTrue)),
	},
	"DELETE /state/folders": {
		Description: "Deletes a folder. One that still has servers is deleted with with_nodes=1, together with them, or with keep_servers=1: then they are moved out of it, with their links. Answers {ok, deleted: {id, name, nodes_removed, links_removed, directions_updated, moved?: {target, refs}, dangling}}: deleted.moved — what led to its group and goes to target now, dangling — what still names its servers; with keep_servers also moved: [{from, tag}] and affected. keep_servers for a folder that is off: its servers that are on themselves get into the config." + rebuiltNote,
		Query: []helpParam{
			query("folder", true, "id or name of the folder"),
			query("with_nodes", false, "1 — delete its servers too"),
			query("keep_servers", false, "1 — move its servers out of it first"),
			foldTargetQuery,
		},
	},
	"GET /state/outbounds/resolved": {
		Description: "{\"outbounds\":[…]} — Directions merged with the template: tag, type, options, filters, addOutbounds, disabled, auto.",
	},
	"GET /state/log-level": {
		Description: "Log level of the core: level (saved, may be empty), effective (in use), default, allowed.",
	},
	"PATCH /state/log-level": {
		Description: "Sets the log level of the core, rebuilds the config and restarts the running core: active connections are dropped. Answers 202 {ok, level, warning}.",
		Body: body(`{"level":"debug"}`,
			must("level", "string", "trace, debug, info, warn, error, fatal or panic; the usual one is warn")),
	},
	"GET /settings/user-agent": {
		Description: "User-Agent the subscriptions are requested with: user_agent (saved, may be empty), default, effective.",
	},
	"PATCH /settings/user-agent": {
		Description: "Sets the User-Agent for all subscriptions; used from the next update on. Some providers answer differently to different clients.",
		Body: body(`{"user_agent":"v2rayN/7.5.0"}`,
			must("user_agent", "string", "\"\" returns the default")),
	},

	"GET /settings/core": {
		Description: "Core (sing-box) of this computer: version (the chosen line, 1.14 or 1.15), installed (exact version, null — there is no core), available (the exact version the launcher installs for each line), default (1.14, recommended), preview (1.15, a preliminary version used at the person's own risk), update_available, install {running, version, progress 0–100, error — why the last installation failed; the previous core stays}. Machines are not affected: their core is changed on the machine.",
	},
	"PATCH /settings/core": {
		Description: "Downloads a core and puts it in place of the one of this computer; the same version again updates or reinstalls it. Answers 202 at once, the result is in install of GET. A running VPN goes on with the old core until it is restarted; the config is written for the new core before that start. When the VPN runs through the service, the person then has to update the service: the launcher shows the command. 1.15 is a preliminary version at the person's own risk: say so before the change. 409 — a download is going on.",
		Body: body(`{"version":"1.15"}`,
			must("version", "string", "1.14 (recommended) or 1.15 (preliminary)")),
	},
	"GET /config/built": {
		Description: "The built config.json of this computer as it is: what of the settings really got into the config — DNS strategy and resolvers, rules, servers. Large. A running core works with the config it was started with. 404 — nothing is built yet: POST /action/rebuild-config.",
	},
	"GET /settings": {
		Description: "{\"settings\":{…}} — the common settings as they act now, under the names of PATCH /settings, and languages — the languages of the interface that are here. A setting this system does not have is absent. User-Agent — GET /settings/user-agent.",
	},
	"PATCH /settings": {
		Description: "Changes the common settings of the launcher; only the fields sent, nothing is changed when one of them is refused (422 names it). Answers {ok, settings}. They act at once; the language — fully after the launcher is started again; the Settings tab shows the new values when it is selected. null brings back the built-in value.",
		Body: body(`{"default_subscription_reload":"4h","ping_test_timeout_ms":3000}`,
			may("subscription_auto_update_disabled", "boolean", "true — subscriptions are not updated by themselves"),
			may("default_subscription_reload", "string", "update period of subscriptions without their own: 4h, 30m"),
			may("default_subscription_max_nodes", "integer", "how many nodes are read from a subscription without its own limit"),
			may("auto_ping_after_connect_disabled", "boolean", "true — servers are not tested after connecting"),
			may("subscription_send_hwid", "boolean", "send the device ID to the providers; some give no nodes without it"),
			may("hwid", "string", "device ID, a UUID; null — a new random one: for the provider this is one more device"),
			may("subscription_device_model_hashed", "boolean", "send a hash instead of the model of the computer"),
			may("ping_test_url", "string", "address the servers are tested with, http:// or https://"),
			may("ping_test_all_concurrency", "integer", "servers tested at once: 1, 5, 10, 20, 50 or 100"),
			may("ping_test_timeout_ms", "integer", "how long one test may take"),
			may("daemon_stop_vpn_on_exit", "boolean", "service engine: turn the VPN off when the launcher quits"),
			may("lang", "string", "language of the interface, one of languages"),
			may("hide_app_from_dock", "boolean", "macOS: no icon in the Dock; the window is hidden, the tray icon opens it"),
			may("elevate_on_start_for_tun", "boolean", "Windows: ask for administrator rights at start when TUN is on"),
			may("autostart", "boolean", "Windows: start the launcher at sign-in"),
			may("autostart_connect", "boolean", "Windows: and connect the VPN; needs autostart")),
	},
	"GET /settings/storage": {
		Description: "{\"storage\": {portable, can_change, reason, data, move_to, leftover, last_error}}: portable — the data lies beside the program; reason — why the mode cannot be changed now; data — where it is, move_to — where it moves when the mode is changed; leftover — what an earlier move left in the old place; last_error — why the change asked for here failed. All the folders — GET /debug/paths.",
	},
	"PATCH /settings/storage": {
		Description: "Switches portable mode, like Portable on the Settings tab: the data moves to the other place and THE LAUNCHER RESTARTS. 202 {ok, changed, restarting: true, from, to} comes before the move; then the API and this chat are gone for some seconds, up to a minute with much data. Afterwards read GET /settings/storage: portable is the new mode, or last_error says why the data stayed. The mode is already the one asked for — 200 with restarting false. 409 — it cannot be changed now: not on a Mac, the VPN is on (POST /action/stop), the program folder is read-only, the launcher runs as administrator.",
		Body: body(`{"portable":true}`,
			must("portable", "boolean", "true — keep the data beside the program; false — in the folder of the system")),
	},

	"GET /taildrop/devices": {
		Description: "{tag, can_share_files, devices: [{id, name, os, user, online, can_send}]} — devices of the tailnet of a running Tailscale server. can_send — a file can be sent to it now; can_share_files false — Taildrop is off for this server or for the tailnet. 404 — no such Tailscale server in the running core.",
		Query:       []helpParam{query("tag", true, "config_tag of the Tailscale server from GET /state/servers")},
	},
	"POST /taildrop/send": {
		Description: "Sends to a device of the tailnet, like Send file… and Send text… : a file of this computer by its full path, a text into the clipboard of the device, or a link that opens there. It cannot be taken back. Text and links work on devices with this launcher or L×Box; others get a small service file. Answers {ok, to: {id, name}, name, size} when it is delivered; a large file takes its time. 422 names the field: the device is offline or does not take files, no such file, a folder, an empty or too large text, not an http(s) link. 502 — not delivered, with the reason.",
		Body: body(`{"tag":"home-tailnet","to":"phone","path":"/Users/me/Documents/plan.pdf"}`,
			must("tag", "string", "config_tag of the Tailscale server it is sent through"),
			must("to", "string", "id or name of the device from GET /taildrop/devices"),
			may("path", "string", "full path of a file on this computer; exactly one of path, text, url"),
			may("text", "string", "text for the clipboard of the device"),
			may("url", "string", "http(s) link to open on the device")),
	},

	"POST /settings/translations/download": {
		Description: "Downloads the translations of the interface. Answers {ok, downloaded, languages}. A new one is chosen with PATCH /settings; started again, the launcher shows the updated texts.",
	},
	"POST /action/download-template": {
		Description: "Downloads the template the configs are built from. Answers {ok, path}. It acts from the next build: POST /action/rebuild-config. 502 — not downloaded, the previous one stays.",
	},

	"GET /traffic/status": {
		Description: "Is traffic being recorded: recording, target, started_at, duration_s, events, events_dropped, was_verbose.",
	},
	"GET /traffic/live": {
		Description: "Recent traffic without recording: {events, cutoff_ts}. An event: TS, Kind (DNSResolve, DNSFail, TCPOpen, TCPClose, UDPOpen, UDPClose, RouterMatch, Rejected), ProcessPath, ProcessName, Domain, IP, Port, Network, OutboundChain, Rule, UpBytes, DownBytes, Issues. Shows which rule and exit an address went through.",
		Query:       []helpParam{query("last", false, "window, Go duration, default 60s, at most 10m; the buffer itself keeps about 60 s")},
	},
	"GET /traffic/sessions": {
		Description: "{\"sessions\":[{id, target, started_at, finished_at, events, was_verbose, active}]} — finished recordings (up to 5) and the current one.",
	},
	"GET /traffic/sessions/": {
		Description: "One recording with all its events (the fields as in GET /traffic/live). May be large.",
	},
	"DELETE /traffic/sessions/": {
		Description: "Deletes one finished recording. The current one → 409: stop it first.",
	},
	"GET /traffic/processes": {
		Description: "{\"processes\":[{path, display_name, events, last_seen}]} — programs seen in recent traffic; path is the target of POST /traffic/start.",
	},
	"POST /traffic/start": {
		Description: "Starts recording traffic: DNS answers, connections, matched rules. Answers {session}. 409 — a recording is already on. Does not change the log level: for DNS and rule details call POST /traffic/verbose first.",
		Body: body(`{"target":"/Applications/Firefox.app/Contents/MacOS/firefox"}`,
			may("target", "string", "path of the program from GET /traffic/processes; empty — all programs"),
			may("verbose", "boolean", "only a mark in the recording that detailed logs were on")),
	},
	"POST /traffic/stop": {
		Description: "Stops the recording and keeps it. Answers {session} with the id for GET /traffic/sessions/{id}. 404 — nothing is being recorded.",
	},
	"POST /traffic/clear": {
		Description: "Deletes every finished recording. Answers {cleared}.",
	},
	"GET /traffic/verbose": {
		Description: "{enabled, current_level} — are detailed logs of the core on (level debug or trace).",
	},
	"POST /traffic/verbose": {
		Description: "Switches detailed logs of the core: level debug or warn. Restarts the running core: active connections are dropped. Answers 202 {ok, level, warning}.",
		Body: body(`{"enabled":true}`,
			must("enabled", "boolean", "true — debug, false or omitted — warn")),
	},

	"POST /warp": {
		Description: "Gets one WARP server with your own parameters, as the Manual tab of Get WARP: registers with Cloudflare from this computer (the key is made here), or takes the saved registration, and adds the server. Nothing is tested and the VPN may be on. For a server that surely works here use POST /warp/quick. Takes up to 2 minutes. Answers 201 {ok, server: {tag, folder_id, type, warnings}, transport, endpoint, address, saved_account, registration, changed}; WireGuard also warp_plus and obfuscated, MASQUE — vhttp, sni, idle_timeout and keep_alive_period; warning — the license key was not accepted and the server is on free WARP. 422 names the field, checked before Cloudflare is asked; 409 — WARP is already being set up, or the same server is in the list; 502 — not registered, registration.attempts say where it broke on each host." + rebuiltNote + schemaNote,
		Body: body(`{"transport":"wireguard","preset":"Masquerade as DNS","folder":"Work"}`,
			may("transport", "string", "wireguard (default) or masque"),
			may("folder", "string", "id or name of an existing folder; omitted — the root"),
			may("forceNew", "boolean", "true — a new registration instead of the saved one, which it replaces; default false"),
			may("licenseKey", "string", "wireguard: WARP+ license; omitted — free WARP. A saved registration without this license is replaced with a new one"),
			may("endpoint", "string", "host or host:port, IPv6 in brackets; without a port 2408, for masque 443; a block of GET /warp/servers such as 162.159.198.0/24 may stand for the host, the address is then a random one of it. The known ones and the NAT64 gateways: GET /warp/servers. Omitted — wireguard: a random address of Cloudflare, without obfuscation engage.cloudflareclient.com:2408; masque: the one named at registration"),
			may("obfuscate", "boolean", "wireguard: AmneziaWG obfuscation; default true"),
			may("preset", "string", "wireguard: WARP default (QUIC masquerade), Masquerade as DNS, Masquerade as STUN, Masquerade as SIP or Aggressive junk (jc 8); quicParams are applied over it"),
			may("quicParams", "object", "wireguard: ip (quic, dns, stun, sip; default quic), sni — masquerade domain (default www.microsoft.com, \"\" — random), ib — browser, only with ip quic (default chrome), jc, jmin, jmax — junk packets (4, 40, 70)"),
			may("vhttp", "string", "masque: auto, h3 or h2; default auto"),
			may("sni", "string", "masque: the name of a website the connection looks like; omitted — a local one for the country of this computer, told by its time zone (Russia — 2gis.com, China — www.baidu.com), otherwise www.apple.com. For a machine in another country name a website usual there; it can be changed later with PATCH /state/servers, body {\"tls\": {\"server_name\": \"…\"}}"),
			may("idle_timeout", "string", "masque: put the tunnel to sleep after this time without traffic, a duration; default 5m, 0s — never; core 1.15 has one time for all such servers, the longest of theirs, and none if one of them never sleeps"),
			may("keep_alive_period", "string", "masque with vhttp auto or h3: interval of keep-alive packets, a duration; default 30s, -1s — off")),
	},
	"POST /warp/quick": {
		Description: "The Auto tab of Get WARP: registers WireGuard and MASQUE (saved registrations are used again), tests up to 15 addresses of each with a temporary core, keeps the first that answers and puts the servers into a new folder WARP (WARP 2… if taken) with automatic selection. Then adds up to three servers with another exit country, through public NAT64 gateways: nat64: [{name: wireguardNat64, masqueNat64 or masqueHandshake, added, tag, in_auto, gateway, loc, colo, delay_ms, reason, message, tried}]. The first two send all traffic through the gateway, so automatic selection leaves them out: the folder is then a list to choose from, its default is the group WARP auto with the rest. masqueHandshake only opens through a gateway, then goes directly and keeps the country; it needs core 1.15. A server that did not work is not added, reason says why, and the run is ready without it too. Works on this computer, for a machine too: what answers here may not answer there. The VPN of this computer must be off, otherwise 409 with outcome vpn_running: turn it off with the consent of the user, it is not started or stopped here. Waits up to 180 s; a longer run goes on and the answer is 202 with running true: read the result from GET /warp/quick. Answers {ok, running, steps: [{id, label, state, from_cache, bypassed, error, attempt}], transports: [{name, registered, tested: [{index, endpoint, domain, result: answered or silent, delay_ms, message}], kept, kept_tag, kept_type}], outcome, outcome_text, folder, folder_id, rule_target (the name for outbound of a rule: the folder picks a working server by itself), changed}; outcome: ready, partly_ready, no_working_server, check_not_started (the test core did not start, the reason is in hint: the network is not at fault), could_not_register, failed or stopped. Without a working server nothing is added, only new registrations are saved. 409 with running true — WARP is already being set up." + rebuiltNote + schemaNote,
		Query:       []helpParam{query("wait", false, "seconds to wait for the result, 0..180, default 180; only in the address")},
		Body: body(`{"retry":"masque"}`,
			may("retry", "string", "awg or masque: repeat only this one, the server goes into the folder of the last run; omitted — both, a new folder")),
	},
	"GET /warp/servers": {
		Description: "What Server and Port in the window of a WARP server offer: {network_ipv6, wireguard: {direct: [{server, recommended}], blocks: [{block, needs_ipv6 — an IPv6 block, zero_trust: true — the network of the Zero Trust client, not for the WARP registered here; over MASQUE they are in direct and blocks, and have no handshake_detour: not checked}] — send a block as server and a random address of it is written, nat64_list: [{server, nat64: the city, country, needs_ipv6}], ports, fallback_ports, nat64_ports}, masque: the same, and in direct http — the versions of HTTP the address has, handshake_detour — does it work with one, handshake_detour_udp_only: true — only through a jump server that carries UDP (core 1.15.0-lx.1-rc.19 or newer, handshake_detour_mode not h2), needs_ipv6 — an IPv6 address; blocks: [{block, http, handshake_detour}]; reliable_ports — the reliable ports, the most reliable first, direct addresses only: over HTTP/3 the other ports do not open on every network, over HTTP/2 they do}. site_names — the names offered for SNI of MASQUE and the masquerade domain of WireGuard; set them with body of PATCH /state/servers: {\"tls\":{\"server_name\":…}} or {\"ip\":\"quic\",\"id\":…}, null removes. The lists are advice: any address and any port from 1 to 65535 may be sent. Addresses without the HTTP version the server uses are left out when tag is sent. nat64_list is the same WARP behind a public NAT64 gateway: it exits in the country of the gateway and is reached over IPv6 only. network_ipv6 — has the network of this computer IPv6, without the VPN; null for a machine: unknown. With tag — the lists of this server at the top level, and tag, server, port, nat64 (the gateway it is behind or null), ipv6_warning — the address needs IPv6, the network has none and there is no detour (with handshake_detour a detour cannot be set: choose an IPv4 address); detour_hint {kind: network, noIpv6, machine, detour or detourNoIpv6, text, warning: true — it will not connect as it is, use_as_detour: the server to send as detour of PATCH /state/servers}. Change the address with PATCH /state/servers, server and port.",
		Query: []helpParam{
			query("tag", false, "tag of a WARP server"),
			query("folder", false, "id or name of its folder; omitted — a root server"),
		},
	},
	"GET /warp/quick": {
		Description: "Progress or result of the last WARP quick start since the launcher was started, the fields as in POST /warp/quick; outcome null — it is running or there was none.",
	},
	"POST /warp/quick/stop": {
		Description: "Stops the WARP quick start started by POST /warp/quick: no server is added, registrations already made stay saved. Answers its last state with already_stopped false; nothing is running — {ok, already_stopped: true}. A run started in the Get WARP window is stopped there.",
	},
	"GET /warp/last-attempt": {
		Description: "{attempt: {kind: wireguard or masque, started_at, finished_at, ok, final_host, bypassed, attempts: [{host, address, mode, ok, stage: DNS, TCP, TLS, HTTP or Response, error, ms}]}} — the last registration with Cloudflare from this computer, in the window or here; null — there was none since the launcher was started.",
	},

	"GET /backup/formats": {
		Description: "reads — values of lx_backup that import accepts, writes and default — the format of export.",
	},
	"GET /backup/export": {
		Description: "All settings as an LX Backup file, keys included; the same file as Export on the Files tab. Without envelope the answer is the file itself, codes of what it could not carry are in the X-Backup-Warnings header.",
		Query: []helpParam{
			query("format", false, "only 1.0"),
			query("envelope", false, "1 — answer {format, file_name, file, warnings}"),
		},
	},
	"POST /backup/import": {
		Description: "Merges an LX Backup file into the settings: subscriptions match by URL, servers by what they connect to, folders by name, chains and Directions by tag. A subscription or a folder that is already here takes ALL its settings from its record in the file: what the record leaves out — tag_policy (prefix, postfix), update (interval), replace (group), detour, identity (User-Agent, HWID) — is erased, the nodes stay. So never write a record of an existing one by hand: take it from GET /backup/export, change what is needed and send that record back whole. Records that are not in the file are not touched. A file with the rules key replaces all routing rules, even with an empty list; without the key the rules stay. Answers {ok, format, warnings, applied, config_rebuilt}; applied counts what was taken: rules, sources, directions, the added and updated records by kind, vars — the settings written, the default Direction among them. To change a subscription or a folder use PATCH /state/subscriptions and PATCH /state/folders: they touch only the fields sent. To add one server or rule use POST /state/servers or POST /state/rules." + rebuiltNote + schemaNote,
		Body: &helpBody{
			Description: "The backup file itself, as GET /backup/export returns it; not the envelope.",
			Fields: []helpField{
				must("lx_backup", "integer", "format marker, a value from reads of GET /backup/formats"),
				may("sources", "array", "servers, folders with nodes, subscriptions, chains; the record of a subscription or a folder that is already here replaces all its settings"),
				may("directions", "array", "Directions"),
				may("rules", "array", "routing rules; the key replaces all of them"),
				may("dns", "object", "the dns section"),
				may("vars", "object", "settings by name, strings"),
				may("route", "object", "default Direction"),
				may("warp", "array", "WARP registrations"),
			},
			Example: json.RawMessage(`{"lx_backup":4,"vars":{"urltest_interval":"5m"}}`),
		},
	},

	"GET /logs": {
		Description: "Logs, newest first: [{ts, level, source, message}]. ts is UTC and may be empty: the core run as a service writes seconds since its start inside message. Without source — the launcher log, then the core log, each up to tail. How much is written depends on the log level: GET /state/log-level for the core.",
		Query: []helpParam{
			query("source", false, "launcher (or app), core, api — calls to the Clash API of the core"),
			query("level", false, "comma-separated list of levels to keep: error, warning, info, debug, trace"),
			query("tail", false, "how many entries, default 200, at most 1500; limit is accepted too"),
			query("q", false, "keep entries whose message contains this text, case-insensitive"),
		},
	},
	"POST /proxies/switch": {
		Description: "Selects the exit of a Direction in the running core of this computer, like Use on a server of the Local tab; the choice is kept until the launcher exits. Answers {ok, group, name, previous, changed}. 409 — the core is not running, 404 — the group has no such member, 502 — the core refused (a group that picks its exit itself cannot be switched). Groups and current exits: GET /assistant/overview.",
		Body:        body(`{"group":"proxy-out","name":"JP-01"}`, switchFields...),
	},
	"POST /assistant/check-url": {
		Description: "Does an address open right now; why it goes this way — POST /diagnostics/route. method in the answer says how it was checked; it depends on engine in GET /assistant/overview. connection_test (the core run as a service): the core makes the request the way ordinary traffic goes, by the routing rules, or through outbound; up to 20 s; {method, outcome: ok | failed | timeout | busy | vpn_off, failed_stage: dns | route | tunnel | connect | tls | http, error, http_status, elapsed_ms, route: {direction, exit, direct, blocked}, findings, advice}. clash_delay (the classic engine): the core only measures how long the server takes to answer through outbound; the routing rules are not applied and the HTTP status is unknown, so the answer is shorter: {method, outcome: ok | failed | timeout, error, elapsed_ms, route: {direction, exit}, rules_applied: false, exit_works (does the exit answer at all), advice}; this measurement is written to the node as its delay, so an auto group may switch nodes for a moment — do not repeat it in a loop; only https addresses (http → 501); an unknown outbound → 404. ok there means that the server answered, not that the page is right.",
		Body: body(`{"url":"https://youtube.com"}`,
			must("url", "string", "http or https address; without a scheme — https"),
			may("outbound", "string", "tag of a Direction, a group or a node to go through; omitted — by the routing rules; in the classic engine — the default Direction of the config")),
	},
	"POST /assistant/check-exit": {
		Description: "Which address and country the sites see when traffic goes through an exit: the core opens 1.1.1.1/cdn-cgi/trace through it. Answers {outcome: ok | failed | vpn_off, country (two letters), ip, exit (the node used), error}. Works only when the core is run as a service (engine daemon in GET /assistant/overview). In the classic engine → 501: the core reports only the time of an answer there, not its text, so the country cannot be known; do not guess it from the name of the node. POST /assistant/check-url works in both engines.",
		Body: body(`{"outbound":"proxy-out"}`,
			must("outbound", "string", "tag of a Direction, a group or a node; direct-out — without the VPN. direction is accepted as another name of this field")),
	},
	"GET /diagnostics/time": {
		Description: "Is the clock of this computer right. The clock is not changed. {outcome, device_time, exact_time, offset_ms (device minus exact: below zero the clock is slow), precision_ms, source: ntp | https, server, zone, zone_offset_s, limit_ms, within_limit, advice, error}; over 30 s a part of the servers does not connect. Asks Cloudflare, Google and pool.ntp.org by NTP, then the sites of Cloudflare, Google and Yandex; up to 9 s.",
		Query:       []helpParam{query("server", false, "own NTP server to ask instead")},
	},
	"POST /diagnostics/keys": {
		Description: "Makes keys on this computer. They are not saved in the settings; in the AI chat they stay in the conversation. wireguard → {private_key, public_key}, base64; with private_key (its label too) → {public_key} of it; uuid → {uuid}, version 4. In the AI chat private_key and uuid come to the assistant as labels: a label put into the answer word for word is shown to the person as the real key with a Copy button, so do show it; the same label is the value of the key when a server is added.",
		Body: body(`{"kind":"wireguard"}`,
			must("kind", "string", "wireguard | uuid"),
			may("private_key", "string", "wireguard: count the public key of this one, make no new pair")),
	},

	"POST /diagnostics/rule-sets": {
		Description: ruleSetsDoc,
		Body:        targetBody,
	},
	"POST /diagnostics/dns": {
		Description: "What a name resolves to, three answers side by side: system — the DNS of this computer, core — what a program gets through the VPN (A, AAAA, HTTPS only), server — the chosen one. {outcome, name, verdict: same | different | suspicious | incomplete, signs: [{code, source, address}], answers: [{source, server, outcome, elapsed_ms, intercepted (the core takes over port 53, it could answer instead), records: [{type, name, value, ttl}], empty, failed: [{type, error}], error}], error}. different is usual for big sites and proves nothing. With the VPN on the system is asked only if that goes through the VPN too, else its outcome is not_asked: not a failure, see system. The name goes to all who are asked; the chosen server is Cloudflare by default.",
		Body:        dnsBody,
	},
	"POST /diagnostics/whois": {
		Description: "Who owns a domain or an IP. Domain: {outcome, kind, target (the registered name), source: rdap | whois, server, owner (null — hidden), registered, registrar, created, updated, expires, name_servers, status, error}. IP: owner, network, range, country. The domain or the IP goes to the registry named in server.",
		Body:        targetBody,
	},
	"POST /diagnostics/route": {
		Description: routeDoc + " vpn_off and unsupported (the classic engine) — only dns by the system.",
		Body:        routeBody,
	},
	"POST /diagnostics/exits": {
		Description: exitsDoc + " vpn_off — only direct. The classic engine: https only, no failed_stage and http_status.",
		Body:        exitsBody,
	},
	"POST /remote/machines/{id}/diagnostics/rule-sets": {
		Description: "POST /diagnostics/rule-sets by the settings of the machine. " + machineDiag,
		Body:        targetBody,
	},
	"POST /remote/machines/{id}/diagnostics/dns": {
		Description: "POST /diagnostics/dns from the machine: core — its core, server — asked by its core, only https://…; system is unsupported. " + machineDiag,
		Body:        dnsBody,
	},
	"POST /remote/machines/{id}/diagnostics/route": {
		Description: "POST /diagnostics/route by the rules of the machine; source_ip — a device behind it. " + machineDiag,
		Body:        routeBody,
	},
	"POST /remote/machines/{id}/diagnostics/exits": {
		Description: "POST /diagnostics/exits through the servers of the machine. " + machineDiag,
		Body:        exitsBody,
	},

	"GET /assistant/overview": {
		Description: "Start here. launcher and core versions, engine (classic — a process of the launcher, daemon — a service), vpn_status (started | stopped), selected_group, active_proxy, default_route (where traffic without a rule goes), directions [{tag, name, enabled, exit_count, exits_from, current_exit}], sources [{kind: folder | subscription, title, enabled, rule_target, make_group}], counts (subscriptions, folders, servers, servers_enabled, chains, nodes, nodes_enabled, rules, rules_enabled, dns_servers, dns_rules; …_enabled — with the folder or the subscription on), config_stale (the settings were changed after the last build, the next start of the VPN builds the config again; null — there is no built config), build_checked (was the config built since the launcher started), build_errors [{kind, subject, reason, code, node_count}] of the last build, subs_last_updated_unix. current_exit empty with exits_from config or nothing — what is selected is not known, the core does not say. counts, directions, sources and default_route null — the settings could not be read, see state_error." + sourceTargetNote + exitsNote,
	},

	"POST /proxies/delay": {
		Description: "Measures the delay of one node or group of the local core. Answers {ok, name, url, delay_ms, elapsed_ms, error}. 404 — no such tag, 409 — the core is not running, 503 — the core is not run as a service.",
		Body: body(`{"name":"JP-01"}`,
			must("name", "string", "tag of the node or group"),
			may("url", "string", "address to open; default — the ping address of the settings"),
			may("timeout_ms", "integer", "default — the ping timeout of the settings, at most 120000")),
	},
	"GET /pool": {
		Description: "Pool of a balancing group: slots [{slot, tag, delay_ms, quarantined, connections, confirmed_failures}], shifted_keys, marked_keys, frozen, frozen_seconds.",
		Query:       []helpParam{query("group", true, "tag of the group")},
	},
	"POST /chains/{tag}/probe": {
		Description: "Which hop of a chain is slow or broken: measures the path up to every position. Answers runs, deltas (cost of each hop), worst.",
		Body: body(`{"repeat":2}`,
			may("repeat", "integer", "runs, default 2, at most 10; the first one is slower because the tunnels come up"),
			may("timeout_ms", "integer", "per position, default 15000, at most 120000"),
			may("link", "string", "address to open; default — the ping address of the settings")),
	},
	"POST /impair/{outbound}/set": {
		Description: "Test outbound only: makes its line worse right now.",
		Body: body(`{"link_params":{"delay":"200ms"}}`,
			may("link_params", "object", "parameters of the line, as in the core's docs-lx/lx-impair.md"),
			may("sublinks", "array or false", "sublinks; false removes them")),
	},
	"POST /impair/{outbound}/schedule": {
		Description: "Test outbound only: replaces its schedule.",
		Body: body(`{"entries":[]}`,
			must("entries", "array", "schedule entries; [] stops the schedule and restores the config"),
			may("start", "string", "\"\", now or first_use"),
			may("repeat", "string", "\"\" or a duration such as 60s")),
	},

	"POST /daemon/pair": {
		Description: "Pairs the launcher with the local service. The invite is single-use: after a failure ask for a new one. Answers {ok, status}.",
		Body:        body(`{"invite":"127.0.0.1:19091#FINGERPRINT#CODE"}`, pairFields...),
	},
	"POST /daemon/unpair": {
		Description: "Forgets the pairing with the local service: keys, pin and secret are deleted, the launcher can no longer control it. A new invite is needed to pair again.",
	},
	"PATCH /daemon/settings": {
		Description: "Changes the address or the secret of the paired local service. A wrong value cuts the launcher off from it. Answers {ok, status}.",
		Body: body(`{"addr":"127.0.0.1:19091"}`,
			may("addr", "string", "host:port; at least one of the fields is required"),
			may("secret", "string", "secret of the service")),
	},
	"POST /daemon/engine": {
		Description: "Chooses how the core is run. Only while the VPN is off (else 409); daemon needs a paired service. Answers {ok, mode}.",
		Body:        body(`{"mode":"daemon"}`, must("mode", "string", "classic or daemon")),
	},
	"POST /daemon/raw/rest": {Description: "Any admin REST call to the local service." + rawRESTAnswer, Body: rawRESTBody},
	"POST /daemon/raw/grpc": {Description: "Any gRPC call to the local service." + rawGRPCAnswer, Body: rawGRPCBody},

	"POST /remote/machines": {
		Description: "Pairs the launcher with a remote machine. The invite is single-use: after a failure ask for a new one. Answers {ok, machine}.",
		Body: body(`{"invite":"192.168.10.1:19091#FINGERPRINT#CODE","name":"Router"}`,
			append([]helpField{
				may("name", "string", "display name"),
				may("addr", "string", "host:port to use instead of the one in the invite"),
			}, pairFields...)...),
	},
	"PATCH /remote/machines/{id}": {
		Description: "Changes the entry of a machine; send only the fields to change. Answers {ok, machine}. A new system or architecture is also written to the settings of the machine: its config is built for it from the next build.",
		Body: body(`{"name":"Router"}`,
			may("name", "string", "display name"),
			may("addr", "string", "host:port of the service"),
			may("goos", "string", "system of the machine, for example linux"),
			may("goarch", "string", "architecture, for example arm64"),
			may("ssh", "string", "user@host[:port] for the service commands; \"\" — root at the host of addr"),
			may("init_system", "string", "\"\" (by architecture), systemd or procd"),
			may("secret", "string", "secret of the service of the machine, when it was changed there; \"\" — none"),
			may("auto_deploy_subscriptions", "boolean", "deploy the config by itself when subscriptions change")),
	},
	"POST /remote/machines/reorder": {
		Description: "Sets the order of the machines on the Remote tab. Answers {ok, machines}.",
		Body: body(`{"order":["router","server"]}`,
			must("order", "array", "ids of all the machines, each exactly once; empty — the order they were added in")),
	},
	"POST /remote/machines/import": {
		Description: "Takes the machines of another copy of the launcher on this computer: entries, keys and settings. A machine whose address is already here is passed over. Answers {ok, added, machines}. 422 — the file is not there or is not a list of machines.",
		Body: body(`{"path":"/Users/me/old/bin/remote-daemons.json"}`,
			must("path", "string", "full path of remote-daemons.json in the folder bin of the data of that copy; the keys are beside it")),
	},
	"DELETE /remote/machines/{id}": {
		Description: "Removes the machine and its keys from the launcher. Access is not revoked on the machine itself.",
	},
	"POST /remote/machines/{id}/repair": {
		Description: "Pairs again with a new client key; the profile of the machine is kept. Answers {ok, machine}.",
		Body: body(`{"invite":"192.168.10.1:19091#FINGERPRINT#CODE"}`,
			append([]helpField{may("addr", "string", "host:port to use instead of the one in the invite")}, pairFields...)...),
	},
	"POST /remote/machines/{id}/profile/copy-from": {
		Description: "Replaces the whole profile of the machine with the profile of another one. 409 — it already has a profile and overwrite is not true. It copies the network interfaces and the gateway mode too; POST /remote/machines/{id}/state/copy-from leaves those of the machine and takes the settings of this computer as well.",
		Body: body(`{"source_id":"other-machine","overwrite":true}`,
			must("source_id", "string", "id of the machine to copy from"),
			may("overwrite", "boolean", "true — replace the existing profile")),
	},
	"GET /remote/machines/{id}/health": {
		Description: "Is the machine reachable and what runs on it: reachable, error, core_status, last_error, version, active_sha (config in use), last_good_sha, uptime_seconds, core_required, core_outdated.",
	},
	"POST /remote/machines/{id}/core/start":    {Description: "Starts the core of the machine."},
	"POST /remote/machines/{id}/core/stop":     {Description: "Stops the core of the machine: everyone who uses the VPN through it loses it."},
	"POST /remote/machines/{id}/core/rollback": {Description: "Returns the machine to the last config that worked; its core restarts."},
	"POST /remote/machines/{id}/config/rebuild": {
		Description: "Builds the config of the machine from its profile, like Save in its Configurator. Answers {ok, path, config_sha, changed, deployed, check_error}; check_error — the file is written, but the core of this launcher rejected it. With deploy=1 also sends it to the machine: its core restarts and connections through it are dropped. 404 — no profile yet, 422 — the build failed or the machine rejected the config, 503 — the launcher runs without a window.",
		Query:       []helpParam{query("deploy", false, "1 — deploy the built config to the machine")},
	},
	"POST /remote/machines/{id}/deploy": {
		Description: "Sends rule sets and the built config to the machine: its core restarts and connections through it are dropped. Answers {ok, resources_uploaded, resources_kept, resources_rejected, settings_refused, config_sha}. settings_refused — settings the service of the machine turned off until its administrator allows them, entries {node, name}; the rest of the config works. 422 — the machine rejected the config and keeps the running one; 404 — nothing is built, call config/rebuild first. Usually sent without a body.",
		Body: body(`{}`,
			may("config", "object", "a whole sing-box config to deploy instead of the built one")),
	},
	"POST /remote/machines/{id}/auto-deploy/run": {
		Description: "Updates the subscriptions of the machine, builds its config and deploys it if only nodes changed. Answers {result, deployed, sha_before, sha_after, note, code}. Waits for the end of the download, the build and the deploy.",
		Query:       []helpParam{query("force_refresh", false, "1 — update all subscriptions, not only stale ones")},
	},
	"GET /remote/machines/{id}/proxies": {
		Description: "{group, selected, proxies} of the machine's core.",
		Query:       []helpParam{query("group", false, "tag of the group from …/groups; default — the first one")},
	},
	"POST /remote/machines/{id}/proxies/switch": {
		Description: "Selects the exit of a group in the machine's core: changes the route of everyone who uses it.",
		Body:        body(`{"group":"proxy-out","name":"JP-01"}`, switchFields...),
	},
	"POST /remote/machines/{id}/proxies/delay": {
		Description: "Measures the delay of one node from the machine, not from this computer. Answers {ok, name, delay_ms}; a node that does not answer — 500 with error.",
		Body: body(`{"name":"JP-01"}`,
			must("name", "string", "tag of the node or group"),
			may("url", "string", "address to open; default — the ping address of the settings"),
			may("timeout_ms", "integer", "default — the ping timeout of the settings, at most 120000")),
	},
	"GET /remote/machines/{id}/pool": {
		Description: "Pool of a balancing group of the machine, the same form as GET /pool.",
		Query:       []helpParam{query("group", true, "tag of the group")},
	},
	"POST /remote/machines/{id}/assistant/check-url": {
		Description: "Does an address open from the machine right now: its core makes the request, not this computer. The form of the answer is that of POST /assistant/check-url with method connection_test: {method, outcome: ok | failed | timeout | busy | vpn_off, failed_stage: dns | route | tunnel | connect | tls | http, error, http_status, elapsed_ms, route: {direction, exit, direct, blocked}, findings, advice}; up to 35 s. vpn_off — the core of the machine is not running. 502 — the machine is unreachable: nothing is known about the address then. Changes nothing on the machine.",
		Body: body(`{"url":"https://youtube.com"}`,
			must("url", "string", "http or https address; without a scheme — https"),
			may("outbound", "string", "tag of a Direction, a group or a node of the machine to go through; omitted — by its routing rules")),
	},
	"POST /remote/machines/{id}/assistant/check-exit": {
		Description: "Which address and country the sites see when traffic of the machine goes through an exit: its core opens 1.1.1.1/cdn-cgi/trace through it. Answers {outcome: ok | failed | vpn_off, country (two letters), ip, exit (the node used), error}. 502 — the machine is unreachable. Changes nothing on the machine.",
		Body: body(`{"outbound":"proxy-out"}`,
			must("outbound", "string", "tag of a Direction, a group or a node of the machine; direct-out — without the VPN, the address of the machine itself. direction is accepted as another name of this field")),
	},
	"GET /remote/machines/{id}/assistant/overview": {
		Description: "Start here for a machine. The fields of GET /assistant/overview, about the machine: machine {id, name}, reachable, error (why it did not answer), last_error (the last config the machine rejected or failed to start), launcher, core (version on the machine), engine (always daemon), vpn_status (started | stopped | unknown — the machine did not answer), selected_group (its first group) and active_proxy, default_route, directions [{tag, name, enabled, exit_count, exits_from, current_exit}], sources [{kind, title, enabled, rule_target, make_group}], counts, config_stale, subs_last_updated_unix. default_route, directions and counts come from the profile kept in the launcher, they are there for an unreachable machine too and may differ from what is deployed: compare active_sha in …/health. state_error — the profile is missing or not readable, counts, directions and default_route are null then. last_error null — the machine did not answer. build_checked and build_errors — the last build of the config of this machine." + sourceTargetNote + exitsNote,
	},
	"GET /remote/machines/{id}/state/log-level": {
		Description: "Log level of the core saved in the profile of the machine: level (may be empty), is_set, default, effective (what the next build will write), allowed. The machine may still run an older config. 404 — no profile yet.",
	},
	"PATCH /remote/machines/{id}/state/log-level": {
		Description: "Saves the log level in the profile of the machine. Answers {ok, level, config_rebuilt: false}: the running core keeps its level until POST /remote/machines/{id}/config/rebuild?deploy=1, which restarts it and drops the connections through the machine. 404 — no profile yet. When the search is over, return the usual level the same way: debug and trace write a lot.",
		Body: body(`{"level":"debug"}`,
			must("level", "string", "trace, debug, info, warn, error, fatal or panic; the usual one is warn")),
	},
	"POST /remote/machines/{id}/action/ping-all": {
		Description: "Measures the delay of every node of a group from the machine and waits for the end, up to 4 minutes. Answers {ok, group, results: [{name, delay_ms, error}], failed, not_measured}; not_measured — how many nodes were left when the time was up. The results are in the answer only: GET …/proxies does not show them. 404 — no such group, 409 — the core of the machine is not running, 502 — the machine is unreachable.",
		Body: body(`{"group":"proxy-out"}`,
			may("group", "string", "tag of the group from …/groups; default — the first one")),
	},
	"GET /remote/machines/{id}/dns/queries": {
		Description: "DNS queries of the machine collected during the window: {events: [{domain, failed, error, answers, cnames, dns_server, process_path}], truncated}.",
		Query:       windowQuery,
	},
	"GET /remote/machines/{id}/logs": {
		Description: "Core log of the machine: its recent lines and what comes during the window, oldest first. {lines: [{level, message}], truncated}. For the latest lines pass tail: without it the collection stops at max, and in a long log these are the oldest ones. How much is written depends on GET /remote/machines/{id}/state/log-level.",
		Query: append([]helpParam{
			query("level", false, "comma-separated list of levels to keep: error, warning, info, debug, trace"),
			query("q", false, "keep lines whose message contains this text, case-insensitive"),
			query("tail", false, "only the last lines of the window, at most 1500; max is ignored then"),
		}, windowQuery...),
	},
	"PUT /remote/machines/{id}/clients/{key}/label": {
		Description: "Names a device of the machine's network.",
		Body:        body(`{"name":"TV"}`, must("name", "string", "the name")),
	},
	"PUT /remote/machines/{id}/resources/{name}": {
		Description: "Uploads the local copy of this rule set file to the machine. No body. 409 — the file is in use by its config.",
	},
	"POST /remote/machines/{id}/resources/{name}/download": {
		Description: "Copies the file from the machine over its local copy on this computer. No body.",
	},
	"POST /remote/machines/{id}/raw/rest": {Description: "Any admin REST call to the service of the machine." + rawRESTAnswer, Body: rawRESTBody},
	"POST /remote/machines/{id}/raw/grpc": {Description: "Any gRPC call to the service of the machine." + rawGRPCAnswer, Body: rawGRPCBody},
	"POST /remote/machines/{id}/ui/connect": {
		Description: "Points the Servers tab of the launcher at the machine, like Connect on the Remote tab. Nothing changes on the machine. No body.",
	},
}
