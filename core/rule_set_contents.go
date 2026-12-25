package core

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
)

// ruleSetReadTimeout — срок `sing-box rule-set decompile` одного файла.
const ruleSetReadTimeout = 15 * time.Second

// ruleSetContentsCache — состав файлов наборов: разбор большого набора заметен, а
// конфиг собирается на каждую правку. Ключ — путь, размер и время файла.
var ruleSetContentsCache = struct {
	sync.Mutex
	m map[ruleSetFileKey]nodeflow.RuleSetContents
}{m: map[ruleSetFileKey]nodeflow.RuleSetContents{}}

type ruleSetFileKey struct {
	path string
	size int64
	mod  time.Time
}

// ruleSetContents — что лежит в наборе конфига (nodeflow.RuleSetContentsOf):
// домены, IP-сети или то и другое. Читается копия, которую уже скачал лаунчер,
// хотя бы старая; сети не ждёт. false — копии нет или она не разобралась.
func (ac *AppController) ruleSetContents(rs map[string]interface{}) (nodeflow.RuleSetContents, bool) {
	path := ac.ruleSetCopy(rs)
	if path == "" {
		return nodeflow.RuleSetContents{}, false
	}
	info, err := os.Stat(path)
	if err != nil {
		return nodeflow.RuleSetContents{}, false
	}
	key := ruleSetFileKey{path, info.Size(), info.ModTime()}
	cache := &ruleSetContentsCache
	cache.Lock()
	c, ok := cache.m[key]
	cache.Unlock()
	if ok {
		return c, true
	}
	c, err = ac.readRuleSetFile(path)
	if err != nil {
		debuglog.WarnLog("rule set %s: contents unknown: %v", filepath.Base(path), err)
		return c, false
	}
	cache.Lock()
	cache.m[key] = c
	cache.Unlock()
	return c, true
}

// ruleSetCopy — копия набора на этом компьютере: сам path, а для файла машины и
// для набора, который качает ядро, — файл с тем же именем (оно от ссылки) в
// каталогах наборов, самый новый.
func (ac *AppController) ruleSetCopy(rs map[string]interface{}) string {
	path, _ := rs["path"].(string)
	if path != "" && filepath.IsAbs(path) {
		if _, ok := services.SRSFileModTime(path); ok {
			return path
		}
	}
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	if url, _ := rs["url"].(string); path == "" && url != "" {
		name = srstag.FileName(srstag.TagFromURL(srstag.NormalizeURL(url)))
	}
	if name == "" || ac == nil || ac.FileService == nil {
		return ""
	}
	data := ac.FileService.Layout.Data
	dirs := []string{platform.GetRuleSetsDir(data)}
	if list, err := services.NewRemoteRegistry(data).List(); err == nil {
		for _, d := range list {
			dirs = append(dirs, platform.GetRuleSetsDirFor(data, constants.ConfigTargetRemote, d.ID))
		}
	}
	best, bestTime := "", time.Time{}
	for _, dir := range dirs {
		p := filepath.Join(dir, name)
		if mod, ok := services.SRSFileModTime(p); ok && (best == "" || mod.After(bestTime)) {
			best, bestTime = p, mod
		}
	}
	return best
}

// readRuleSetFile читает состав набора.
func (ac *AppController) readRuleSetFile(path string) (nodeflow.RuleSetContents, error) {
	var c nodeflow.RuleSetContents
	f, closeFile, err := ac.openRuleSet(context.Background(), path)
	if err != nil {
		return c, err
	}
	defer closeFile()
	var doc struct {
		Rules []map[string]interface{} `json:"rules"`
	}
	if err := json.NewDecoder(f).Decode(&doc); err != nil {
		return c, err
	}
	for _, r := range doc.Rules {
		c.Add(r)
	}
	return c, nil
}

// openRuleSet открывает набор в текстовой форме: JSON — сам файл, .srs —
// развёрнутый установленным ядром (формат двоичный, его версии знает только оно).
func (ac *AppController) openRuleSet(ctx context.Context, path string) (f *os.File, closeFile func(), err error) {
	remove := func() {}
	if srstag.Format(filepath.Base(path)) != "source" {
		out, err := os.CreateTemp("", "singbox-launcher-ruleset-*.json")
		if err != nil {
			return nil, nil, err
		}
		_ = out.Close()
		remove = func() { _ = os.Remove(out.Name()) }
		ctx, cancel := context.WithTimeout(ctx, ruleSetReadTimeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, ac.FileService.SingboxPath, "rule-set", "decompile", path, "-o", out.Name())
		platform.PrepareCommand(cmd)
		if err := cmd.Run(); err != nil {
			remove()
			return nil, nil, err
		}
		path = out.Name()
	}
	if f, err = os.Open(path); err != nil {
		remove()
		return nil, nil, err
	}
	return f, func() { _ = f.Close(); remove() }, nil
}
