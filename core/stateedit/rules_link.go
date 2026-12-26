package stateedit

// Правила ссылкой lxbox://rules/ или файлом по адресу («Paste rules»): план
// переноса и сам перенос. Разбор и сверка — core/backup, те же, что у окна.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"singbox-launcher/core/backup"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
)

// RulesLinkRow — одна запись файла правил в плане.
type RulesLinkRow struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	// AddedAs — имя, под которым правило приедет: своё занято.
	AddedAs string `json:"added_as,omitempty"`
	// Skipped — почему запись не переносится.
	Skipped  string   `json:"skipped,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	// Record — запись, какой она встанет в настройки.
	Record interface{} `json:"record,omitempty"`
}

// RulesLinkPlan — что будет добавлено и что нет.
type RulesLinkPlan struct {
	// Plan — отпечаток плана: перенос делает ровно то, что показали.
	Plan       string         `json:"plan"`
	Rules      []RulesLinkRow `json:"rules"`
	DNSServers []RulesLinkRow `json:"dns_servers"`
	DNSRules   []RulesLinkRow `json:"dns_rules"`
}

// RulesLinkPick — номера записей к переносу; nil — все, что переносятся.
type RulesLinkPick struct {
	Rules      *[]int `json:"rules"`
	DNSServers *[]int `json:"dns_servers"`
	DNSRules   *[]int `json:"dns_rules"`
}

// rulesImportEnv — что знает получатель; состав — как у окна.
func rulesImportEnv(st *state.State, td *template.TemplateData) backup.RulesImportEnv {
	env := backup.RulesImportEnv{RuleIDs: map[string]bool{}, Targets: RuleTargets(st, td), DNSServerTags: templateDNSTags(td)}
	env.Targets["reject"], env.Targets["drop"] = true, true
	for _, r := range st.Rules {
		if r.Kind != state.RuleKindPreset {
			env.RuleIDs[state.StableRuleID(r)] = true
		}
	}
	required := td.RequiredOutboundTags()
	for i := range st.Directions {
		if d := &st.Directions[i]; !d.Disabled && required[d.Tag] {
			env.Fallback = d.Tag
			break
		}
	}
	for _, srv := range st.DNS.Servers {
		env.DNSServerTags[dnsServerTag(srv)] = true
	}
	for _, r := range st.DNS.Rules {
		if r.Kind == state.DNSRuleKindUser {
			env.DNSRules = append(env.DNSRules, state.DNSRule{Kind: r.Kind, Name: r.Name, Enabled: r.Enabled, Body: r.Body})
		}
	}
	return env
}

func planRulesLink(st *state.State, td *template.TemplateData, data []byte) (backup.RulesImportPlan, backup.RulesImportEnv, *RulesLinkPlan, error) {
	env := rulesImportEnv(st, td)
	f, err := backup.ParseRulesFile(data)
	if err != nil {
		return backup.RulesImportPlan{}, env, nil, RefuseLink(err)
	}
	plan := backup.PlanRulesImport(f, env)
	view := &RulesLinkPlan{Rules: []RulesLinkRow{}, DNSServers: []RulesLinkRow{}, DNSRules: []RulesLinkRow{}}
	for i, it := range plan.Rules {
		row := RulesLinkRow{Index: i, Name: it.Label, AddedAs: it.NewName, Skipped: it.Skip}
		for _, w := range it.Warnings {
			text, args := w.Text()
			row.Warnings = append(row.Warnings, fmt.Sprintf(text, args...))
		}
		if it.OK {
			row.Record = it.Rule
		}
		view.Rules = append(view.Rules, row)
	}
	for i, it := range plan.DNSServers {
		row := RulesLinkRow{Index: i, Name: it.Label, Skipped: it.Skip}
		if it.OK {
			row.Record = it.Server
		}
		view.DNSServers = append(view.DNSServers, row)
	}
	for i, it := range plan.DNSRules {
		row := RulesLinkRow{Index: i, Name: it.Label, Skipped: it.Skip}
		if it.OK {
			row.Record = it.Rule
		}
		view.DNSRules = append(view.DNSRules, row)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		return plan, env, nil, fmt.Errorf("rules link: %w", err)
	}
	sum := sha256.Sum256(raw)
	view.Plan = hex.EncodeToString(sum[:8])
	return plan, env, view, nil
}

// RefuseLink — отказ из-за самой ссылки или файла по ней.
func RefuseLink(err error) error { return refuseRule("link", "%s", err.Error()) }

// PreviewRulesLink — план переноса файла правил data; состояние не меняется.
func PreviewRulesLink(st *state.State, td *template.TemplateData, data []byte) (*RulesLinkPlan, error) {
	_, _, view, err := planRulesLink(st, td, data)
	return view, err
}

// ImportRulesLink добавляет записи файла data: правила — в конец своих, DNS —
// в конец списков. id — отпечаток показанного плана; план с тех пор другой
// (файл по адресу или настройки изменились) — отказ.
func ImportRulesLink(st *state.State, td *template.TemplateData, data []byte, id string, pick RulesLinkPick) (*RulesLinkPlan, error) {
	plan, env, view, err := planRulesLink(st, td, data)
	if err != nil {
		return nil, err
	}
	if id != view.Plan {
		return nil, conflictErr("the plan is not the one that was shown: the file or the settings changed since. Ask for it again with POST /state/rules/import/preview%s", nothingChanged)
	}
	marks := func(field string, rows []RulesLinkRow, picked *[]int) ([]bool, []RulesLinkRow, error) {
		on := make([]bool, len(rows))
		if picked == nil {
			for i := range rows {
				on[i] = rows[i].Skipped == ""
			}
		} else {
			for _, i := range *picked {
				if i < 0 || i >= len(rows) {
					return nil, nil, refuseRule(field, "%s: there is no record %d in the plan", field, i)
				}
				if rows[i].Skipped != "" {
					return nil, nil, refuseRule(field, "%s: record %d %q is not transferred: %s", field, i, rows[i].Name, rows[i].Skipped)
				}
				on[i] = true
			}
		}
		added := []RulesLinkRow{}
		for i := range rows {
			if on[i] {
				added = append(added, rows[i])
			}
		}
		return on, added, nil
	}
	done := &RulesLinkPlan{Plan: id}
	var onRules, onServers, onDNS []bool
	if onRules, done.Rules, err = marks("pick.rules", view.Rules, pick.Rules); err != nil {
		return nil, err
	}
	if onServers, done.DNSServers, err = marks("pick.dns_servers", view.DNSServers, pick.DNSServers); err != nil {
		return nil, err
	}
	if onDNS, done.DNSRules, err = marks("pick.dns_rules", view.DNSRules, pick.DNSRules); err != nil {
		return nil, err
	}
	if len(done.Rules)+len(done.DNSServers)+len(done.DNSRules) == 0 {
		return nil, refuseRule("pick", "nothing to add: every record is skipped or left out")
	}
	rules, servers, dnsRules := plan.Pick(onRules, onServers, onDNS, env)
	next := append([]state.Rule(nil), st.Rules...)
	for i, r := range rules {
		n := state.NextUserRuleNum(next)
		r.Num = &n
		next = append(next, r)
		done.Rules[i].Record = r
	}
	st.DNS.Servers = append(st.DNS.Servers, servers...)
	st.DNS.Rules = append(st.DNS.Rules, dnsRules...)
	SetRules(st, td, state.SortRulesByNum(next))
	return done, nil
}
