package core

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"os/exec"
	"path/filepath"
	"strings"

	"singbox-launcher/core/build"
	"singbox-launcher/core/nettools"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
)

// FindInRuleSets — в каких наборах правил настроек лежит адрес, и чьи это
// наборы. machineID пуст — настройки этого компьютера. Читаются скачанные копии;
// «есть в наборе» — не «правило сработает»: порт, программа и порядок правил
// тут неизвестны. resolve — у кого спросить адреса имени.
func (ac *AppController) FindInRuleSets(ctx context.Context, machineID string, target nettools.Target, resolve nettools.Resolver) (nettools.RuleSetAnswer, error) {
	uses, err := ac.ruleSetUses(machineID)
	if err != nil {
		return nettools.RuleSetAnswer{}, err
	}
	return nettools.FindRuleSets(ctx, target, ac.ruleSetSources(uses), resolve), nil
}

// RuleSetOwner — набор и правило настроек, которое его использует.
type RuleSetOwner struct {
	// Set — имя набора без хэша ссылки.
	Set string
	// Rule — имя включённого правила; "" — таких нет или несколько.
	Rule string
}

// RuleSetOwners — набор по его тегу в конфиге ядра: ядро называет правило
// условием, а человек знает его по имени.
func (ac *AppController) RuleSetOwners(machineID string) map[string]RuleSetOwner {
	uses, err := ac.ruleSetUses(machineID)
	if err != nil {
		debuglog.WarnLog("rule sets of the settings: %v", err)
		return nil
	}
	out := map[string]RuleSetOwner{}
	several := map[string]bool{}
	for _, u := range uses {
		tag, _ := u.Body["tag"].(string)
		if url, _ := u.Body["url"].(string); tag == "" && url != "" {
			tag = srstag.TagFromURL(url)
		}
		owner := out[tag]
		owner.Set = u.Name
		if u.Enabled && owner.Rule != u.Rule {
			several[tag] = several[tag] || owner.Rule != ""
			owner.Rule = u.Rule
		}
		if several[tag] {
			owner.Rule = ""
		}
		out[tag] = owner
	}
	return out
}

func (ac *AppController) ruleSetUses(machineID string) ([]build.RuleSetUse, error) {
	layout := ac.FileService.Layout
	path := platform.GetWizardStatePath(layout.Data)
	if machineID != "" {
		path = platform.GetWizardStatePathFor(layout.Data, constants.ConfigTargetRemote, machineID)
	}
	s, err := state.Load(path)
	if err != nil {
		return nil, err
	}
	td, err := template.LoadTemplateData(layout)
	if err != nil {
		return nil, err
	}
	return stateBuildInputs(s, nil, td, layout.Data).Context().Preset.RuleSetUses(), nil
}

// ruleSetSources сводит одинаковые наборы разных правил в один.
func (ac *AppController) ruleSetSources(uses []build.RuleSetUse) []nettools.RuleSetSource {
	var out []nettools.RuleSetSource
	index := map[string]int{}
	for _, u := range uses {
		u := u
		rule := nettools.RuleSetRule{Name: u.Rule, Enabled: u.Enabled, Action: u.Action}
		if u.Outbound != "" {
			rule.Direction = &u.Outbound
		}
		url, _ := u.Body["url"].(string)
		if url != "" {
			url = srstag.NormalizeURL(url)
			if i, ok := index[url]; ok {
				out[i].Rules = append(out[i].Rules, rule)
				continue
			}
			index[url] = len(out)
		}
		src := nettools.RuleSetSource{Name: u.Name, Rules: []nettools.RuleSetRule{rule}}
		if kind, _ := u.Body["type"].(string); kind == "inline" {
			src.Match = func(_ context.Context, name string, ips []netip.Addr) (nettools.RuleSetHit, error) {
				return nettools.MatchRuleSetRules(u.Body["rules"], name, ips)
			}
			out = append(out, src)
			continue
		}
		file := ac.ruleSetCopy(map[string]interface{}{"url": url, "path": u.Body["path"]})
		if file == "" {
			src.Missing = true
			out = append(out, src)
			continue
		}
		src.Updated, _ = services.SRSFileModTime(file)
		src.Match = func(ctx context.Context, name string, ips []netip.Addr) (nettools.RuleSetHit, error) {
			hit, err := ac.matchRuleSetFile(ctx, file, name, ips)
			if err != nil {
				debuglog.WarnLog("rule set %s: %v", filepath.Base(file), err)
			}
			return hit, err
		}
		out = append(out, src)
	}
	return out
}

func (ac *AppController) matchRuleSetFile(ctx context.Context, path, name string, ips []netip.Addr) (nettools.RuleSetHit, error) {
	f, closeFile, err := ac.openRuleSet(ctx, path)
	if err == nil {
		defer closeFile()
		return nettools.MatchRuleSetJSON(f, name, ips)
	}
	if ctx.Err() != nil || srstag.Format(filepath.Base(path)) == srstag.FormatSource {
		return nettools.RuleSetHit{}, err
	}
	// Набор AdGuard ядро не разворачивает, но проверить адрес по нему умеет.
	// Условий, кроме имени, в таком наборе не бывает. Для остальных команда не
	// годится: условие порта или сети она не показывает.
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return nettools.RuleSetHit{}, err
	}
	if name != "" {
		if ok, err := ac.coreMatchesRuleSet(ctx, path, name); err != nil || ok {
			return nettools.RuleSetHit{By: hitBy(ok, nettools.KindDomain)}, err
		}
	}
	for _, ip := range ips {
		if ok, err := ac.coreMatchesRuleSet(ctx, path, ip.String()); err != nil || ok {
			return nettools.RuleSetHit{By: hitBy(ok, nettools.KindIP), IP: ip}, err
		}
	}
	return nettools.RuleSetHit{}, nil
}

func hitBy(ok bool, kind string) string {
	if ok {
		return kind
	}
	return ""
}

// coreMatchesRuleSet — `sing-box rule-set match`: совпавшие правила ядро
// печатает, код возврата при этом ноль в обоих случаях.
func (ac *AppController) coreMatchesRuleSet(ctx context.Context, path, target string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, ruleSetReadTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ac.FileService.SingboxPath, "rule-set", "match", "-f", srstag.FormatBinary, path, target)
	platform.PrepareCommand(cmd)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return false, err
	}
	return strings.Contains(out.String(), "match rules.["), nil
}
