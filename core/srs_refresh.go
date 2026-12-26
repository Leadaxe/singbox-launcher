package core

// srs_refresh.go — обновление наборов правил (.srs) лаунчером (SPEC 185).
//
// Набор в режиме local — такой же обновляемый ресурс, как подписка: общий
// цикл auto_update.go раз в час находит файлы с истёкшим периодом и качает
// их заново; сборка и старт ядра докачивают только ОТСУТСТВУЮЩИЕ файлы.
// Свежесть — время изменения файла, в state ничего не пишется. Работающее
// ядро перечитывает заменённый local-набор само, поэтому после обновления
// существующего файла конфиг не пересобирается.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/muhammadmuzzammil1998/jsonc"

	"singbox-launcher/core/build"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/constants"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
	"singbox-launcher/internal/srstag"
)

const (
	// srsRefreshParallel — одновременных загрузок наборов (soft cap: правил с
	// наборами может быть много, а источник обычно один — GitHub).
	srsRefreshParallel = 2
	// srsFailureBackoff — пауза после неудачной загрузки набора. Без неё сборка
	// без сети ждала бы полный лимит при каждом вызове, а мёртвая ссылка (404)
	// запрашивалась бы каждый час.
	srsFailureBackoff = time.Hour
	// srsEnsureDeadline — общий лимит докачки отсутствующих файлов внутри
	// сборки конфига.
	srsEnsureDeadline = 20 * time.Second
	// srsSweepDeadline — общий лимит одного обхода цикла / обновления перед Deploy.
	srsSweepDeadline = 5 * time.Minute
)

// ruleSetPlan — local-наборы включённых правил АКТИВНОГО состояния машины и
// каталог, где лаунчер держит её файлы. machineID пуст — локальная машина.
func (ac *AppController) ruleSetPlan(machineID string) ([]build.RuleSetFetch, string, error) {
	layout := ac.FileService.Layout
	statePath := platform.GetWizardStatePath(layout.Data)
	if machineID != "" {
		statePath = platform.GetWizardStatePathFor(layout.Data, constants.ConfigTargetRemote, machineID)
	}
	s, err := state.Load(statePath)
	if err != nil {
		return nil, "", err
	}
	td, err := template.LoadTemplateData(layout)
	if err != nil {
		return nil, "", err
	}
	return ac.ruleSetPlanFor(s, td, machineID)
}

func (ac *AppController) ruleSetPlanFor(s *state.State, td *template.TemplateData, machineID string) ([]build.RuleSetFetch, string, error) {
	ctx := stateBuildInputs(s, nil, td, ac.FileService.Layout.Data).Context()
	if machineID != "" {
		ctx.Preset.Target.SrsLocalDir = platform.GetRuleSetsDirFor(ac.FileService.Layout.Data, constants.ConfigTargetRemote, machineID)
	}
	return ctx.Preset.RuleSetFetches(), ctx.Preset.RuleSetFileDir(), nil
}

// srsRefreshOpts — что и как обновлять.
type srsRefreshOpts struct {
	// onlyMissing — качать только отсутствующие файлы (сборка, старт ядра).
	onlyMissing bool
	// ignoreBackoff — не учитывать паузу после неудачи (повтор, VPN-событие).
	ignoreBackoff bool
	// force — качать всё, не глядя на период: просьба человека.
	force bool
}

// srsRefreshResult — итог обхода.
type srsRefreshResult struct {
	appeared int // файлов не было — появились (конфиг стоит пересобрать)
	updated  int // существующие файлы заменены
	failed   int
	failures []debugapi.RuleSetFailure
}

// refreshFiles качает наборы плана: отсутствующие всегда, существующие —
// когда истёк их период (если не onlyMissing). Не больше srsRefreshParallel
// загрузок сразу. Неудача оставляет прежний файл на месте.
func (t *srsRefreshTracker) refreshFiles(ctx context.Context, fetches []build.RuleSetFetch, dir string, opts srsRefreshOpts) srsRefreshResult {
	type job struct {
		fetch  build.RuleSetFetch
		path   string
		exists bool
	}
	now := time.Now()
	var jobs []job
	for _, f := range fetches {
		path := filepath.Join(dir, srstag.FileName(f.FileTag))
		mod, exists := services.SRSFileModTime(path)
		// SPEC 187: file://-набор сверяется с исходником на каждом обходе —
		// сравнение размера и времени бесплатно, период к нему не применяется
		// (0 по-прежнему выключает автообновление).
		stale := exists && !opts.onlyMissing && (opts.force || f.IntervalHours > 0 &&
			(srstag.IsFileRef(f.URL) || now.Sub(mod) >= time.Duration(f.IntervalHours)*time.Hour))
		if exists && !stale {
			continue
		}
		if !opts.ignoreBackoff && t.inBackoff(path, now) {
			continue
		}
		jobs = append(jobs, job{fetch: f, path: path, exists: exists})
	}
	var res srsRefreshResult
	if len(jobs) == 0 {
		return res
	}
	debuglog.DebugLog("srs refresh: start, %d rule-set(s) to fetch (onlyMissing=%v)", len(jobs), opts.onlyMissing)

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, srsRefreshParallel)
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(j job) {
			defer wg.Done()
			defer func() { <-sem }()
			changed, err := services.RefreshSRS(ctx, j.fetch.URL, j.path)
			t.note(j.path, err != nil)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err != nil:
				res.failed++
				res.failures = append(res.failures, debugapi.RuleSetFailure{URL: j.fetch.URL, Error: err.Error()})
				debuglog.WarnLog("srs refresh: %s: %v (previous file kept)", j.fetch.URL, err)
			case !j.exists:
				res.appeared++
			case changed:
				res.updated++
			}
		}(j)
	}
	wg.Wait()
	debuglog.InfoLog("srs refresh: done, %d new, %d updated, %d failed", res.appeared, res.updated, res.failed)
	return res
}

// runScheduledSRSRefresh — обход цикла автообновления: наборы локальной машины
// с истёкшим периодом и отсутствующие. Зовётся рядом с runScheduledRefresh.
func (ac *AppController) runScheduledSRSRefresh(trigger string, ignoreBackoff bool) {
	if ac == nil || ac.FileService == nil || ac.ctx == nil || ac.IsStorageSwitching() {
		return
	}
	fetches, dir, err := ac.ruleSetPlan("")
	if err != nil {
		debuglog.DebugLog("srs refresh (%s): no plan: %v", trigger, err)
		return
	}
	ctx, cancel := context.WithTimeout(ac.ctx, srsSweepDeadline)
	defer cancel()
	res := ac.autoUpdate.ruleSets.refreshFiles(ctx, fetches, dir, srsRefreshOpts{ignoreBackoff: ignoreBackoff})
	if res.appeared > 0 && ac.StateService != nil {
		// Файла не было — правило было выпавшим. Как после обновления подписки:
		// конфиг помечается устаревшим и пересоберётся при ближайшем старте.
		ac.markConfigOutdated()
	}
	if res.appeared+res.updated > 0 {
		ac.noteRuleSetsUpdated()
	}
	if res.failed > 0 && !ignoreBackoff {
		ac.scheduleSRSRetry()
	}
}

// scheduleSRSRetry — один повтор через autoUpdateRetryDelay, как у подписки.
func (ac *AppController) scheduleSRSRetry() {
	ac.autoUpdate.ruleSets.schedule(func() {
		if ac.ctx.Err() != nil {
			return
		}
		ac.runScheduledSRSRefresh("retry", true)
	})
}

// retryFailedRuleSets — досрочная попытка по VPN-событию для наборов, которые
// не скачались (без VPN GitHub может быть недоступен).
func (ac *AppController) retryFailedRuleSets(trigger string) {
	if ac.StateService == nil || !ac.StateService.IsAutoUpdateEnabled() || !ac.autoUpdate.ruleSets.hasFailures() {
		return
	}
	if !ac.autoUpdate.ruleSets.allowEvent(time.Now()) {
		return
	}
	go ac.runScheduledSRSRefresh(trigger, true)
}

// ensureMissingRuleSets — докачка ОТСУТСТВУЮЩИХ файлов внутри сборки конфига
// (как сборка докачивает подписку без узлов). Истёкший период сборку не
// задерживает. Ошибки не возвращаются: правило без файла выпадет из конфига.
func (ac *AppController) ensureMissingRuleSets(s *state.State, td *template.TemplateData) {
	// ac.ctx == nil — контроллер собран без жизненного цикла (тесты): сети нет.
	if ac == nil || ac.FileService == nil || ac.ctx == nil || s == nil || td == nil {
		return
	}
	fetches, dir, err := ac.ruleSetPlanFor(s, td, "")
	if err != nil || len(fetches) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ac.ctx, srsEnsureDeadline)
	defer cancel()
	ac.autoUpdate.ruleSets.refreshFiles(ctx, fetches, dir, srsRefreshOpts{onlyMissing: true})
}

// EnsureMachineRuleSets — докачка отсутствующих файлов машины перед сборкой её
// config.json, парное к ensureMissingRuleSets: правило без файла сборка
// выбросит, а докачка перед Deploy пришла бы уже после неё. План — по
// сохранённому состоянию машины. Пауза после неудачи не действует: зовут это
// ручной Save и обход раз в час, а не каждый старт ядра.
// true — недостающий файл появился.
func (ac *AppController) EnsureMachineRuleSets(machineID string) bool {
	res := ac.refreshMachineRuleSets(machineID, srsEnsureDeadline, srsRefreshOpts{onlyMissing: true, ignoreBackoff: true})
	return res.appeared > 0
}

// machineRuleSetsNewer — набор скачался уже после сборки config.json машины, и
// его правила в конфиге нет. Правило выпало вместе с набором; сборка вернёт его.
// Обновлённый набор, на который конфиг ссылается, сборки не требует.
func (ac *AppController) machineRuleSetsNewer(machineID, configPath string) bool {
	built, err := os.Stat(configPath)
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		return false
	}
	fetches, dir, err := ac.ruleSetPlan(machineID)
	if err != nil {
		return false
	}
	for _, f := range fetches {
		name := srstag.FileName(f.FileTag)
		if mod, ok := services.SRSFileModTime(filepath.Join(dir, name)); ok && mod.After(built.ModTime()) &&
			!strings.Contains(string(raw), "/"+name+`"`) {
			return true
		}
	}
	return false
}

// RefreshMachineRuleSets — обновление наборов удалённой машины перед Deploy
// (SPEC 185 §2.3): отсутствующие и с истёкшим периодом. Залить изменившиеся
// файлы — дело Deploy (сравнение по SHA-256).
func (ac *AppController) RefreshMachineRuleSets(machineID string) {
	ac.refreshMachineRuleSets(machineID, srsSweepDeadline, srsRefreshOpts{})
}

// UpdateRuleSetsNow качает заново все наборы профиля: этого компьютера
// (machineID "") или машины. Наборы машины зальёт её Deploy.
func (ac *AppController) UpdateRuleSetsNow(machineID string) (debugapi.RuleSetsUpdate, error) {
	if ac == nil || ac.FileService == nil || ac.ctx == nil {
		return debugapi.RuleSetsUpdate{}, errors.New("launcher is not initialized")
	}
	fetches, dir, err := ac.ruleSetPlan(machineID)
	if err != nil {
		return debugapi.RuleSetsUpdate{}, err
	}
	ctx, cancel := context.WithTimeout(ac.ctx, srsSweepDeadline)
	defer cancel()
	res := ac.autoUpdate.ruleSets.refreshFiles(ctx, fetches, dir, srsRefreshOpts{ignoreBackoff: true, force: true})
	if machineID == "" {
		if res.appeared > 0 && ac.StateService != nil {
			ac.markConfigOutdated()
		}
		if res.appeared+res.updated > 0 {
			ac.noteRuleSetsUpdated()
		}
	}
	return debugapi.RuleSetsUpdate{Total: len(fetches), Added: res.appeared, Updated: res.updated, Failed: res.failures}, nil
}

func (ac *AppController) refreshMachineRuleSets(machineID string, deadline time.Duration, opts srsRefreshOpts) srsRefreshResult {
	if ac == nil || ac.FileService == nil || ac.ctx == nil || machineID == "" {
		return srsRefreshResult{}
	}
	fetches, dir, err := ac.ruleSetPlan(machineID)
	if err != nil {
		debuglog.DebugLog("srs refresh (machine %s): no plan: %v", machineID, err)
		return srsRefreshResult{}
	}
	ctx, cancel := context.WithTimeout(ac.ctx, deadline)
	defer cancel()
	return ac.autoUpdate.ruleSets.refreshFiles(ctx, fetches, dir, opts)
}

// configReferencesMissingRuleSet — config.json ссылается на local-набор,
// которого нет на диске: ядро на таком конфиге не стартует (FATAL initialize
// rule_set). Старт тогда принудительно пересобирает конфиг (SPEC 185 §2.2).
func (ac *AppController) configReferencesMissingRuleSet() bool {
	if ac == nil || ac.FileService == nil {
		return false
	}
	raw, err := os.ReadFile(ac.FileService.ConfigPath)
	if err != nil {
		return false
	}
	var parsed struct {
		Route struct {
			RuleSet []struct {
				Type string `json:"type"`
				Path string `json:"path"`
			} `json:"rule_set"`
		} `json:"route"`
	}
	if err := json.Unmarshal(jsonc.ToJSON(raw), &parsed); err != nil {
		return false
	}
	for _, rs := range parsed.Route.RuleSet {
		if rs.Type != "local" || rs.Path == "" || !filepath.IsAbs(rs.Path) {
			continue
		}
		if _, err := os.Stat(rs.Path); os.IsNotExist(err) {
			debuglog.WarnLog("pre-start: config.json references a missing rule-set file %s — rebuilding", rs.Path)
			return true
		}
	}
	return false
}
