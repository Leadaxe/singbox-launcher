// File draft_reject.go — цикл страховки над черновиком Конфигуратора
// (Final и remote-Save). Кандидат проверяет локальный бинарь; выключения
// идут в model.Sources, не в сохранённый state.
package presentation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"singbox-launcher/core"
	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// BuildFinalReport — сборка «Итога» по снимку модели; из фоновой горутины.
func (p *WizardPresenter) BuildFinalReport() (string, config.BuildGeneration, error) {
	snap := p.buildSnapshot()
	text, gen, err := wizardbusiness.BuildFinalReportConfig(snap)
	p.noteMixinChanged(snap)
	return text, gen, err
}

// noteMixinChanged переносит в модель, какие узлы изменили миксины этой сборки.
func (p *WizardPresenter) noteMixinChanged(snap *wizardmodels.WizardModel) {
	p.InUI(func() { p.model.MixinChangedTags = snap.MixinChangedTags })
}

// BuildReportGen — номер попытки отчёта последнего разбора; из фоновой горутины.
func (p *WizardPresenter) BuildReportGen() (gen config.BuildGeneration) {
	p.InUI(func() { gen = p.model.BuildReportGen })
	return gen
}

// RunDraftRejectPreview — цикл на Final: кандидат проверяется, боевой
// config.json не заменяется. Save остаётся доступной и после Stop.
//
// rejected — отказ, которым цикл кончился: выключать по нему нечего, конфиг
// ядро не приняло. Остановил человек — nil, он уже знает.
func (p *WizardPresenter) RunDraftRejectPreview(first string, progress func(int)) (accepted string, rejected, err error) {
	res, err := p.runDraftRejectLoop(first, "", true, progress)
	if !res.Promoted && !res.StoppedByHuman {
		rejected = res.CheckErr
	}
	return res.Accepted, rejected, err
}

// draftRejectResult — итог прохода цикла над черновиком.
type draftRejectResult struct {
	// Accepted — конфиг последнего круга (принятый либо последний кандидат).
	Accepted string
	Disabled []core.CoreRejectedNode
	// Rejected — они же адресами, для записи о сборке.
	Rejected []core.CoreRejection
	// Promoted — цикл сам заменил promotePath принятым конфигом. false = файл
	// на диске остался прежним (отказ не про узел, Stop, проверять нечем), и
	// записать последний кандидат должен вызывающий. Судить об этом по
	// наличию файла нельзя: от прошлого Save он лежит там всегда.
	Promoted bool
	// CheckErr — последний отказ ядра, если цикл кончился отказом. Молчать о
	// нём нельзя: конфиг, который ядро не приняло, машина не примет тоже.
	CheckErr       error
	StoppedByHuman bool
	// Rebuilt — конфиг пересобирали (ядро отвергло узел); LeftOut — правила,
	// снятые последней пересборкой.
	Rebuilt bool
	LeftOut []services.LeftOutRule
}

// runDraftRejectLoop гоняет кандидат → check → выключение в черновике.
//
// promotePath — куда писать принятый конфиг (remote config.json). Путь
// пустой + noPromote: только превью Final, боевой файл не трогаем.
func (p *WizardPresenter) runDraftRejectLoop(first string, promotePath string, noPromote bool, progress func(int)) (draftRejectResult, error) {
	res := draftRejectResult{Accepted: first}
	if p == nil || p.model == nil {
		return res, nil
	}
	ac := core.GetController()
	if ac == nil || ac.FileService == nil {
		return res, nil
	}
	configPath := promotePath
	if configPath == "" {
		configPath = ac.FileService.ConfigPath
	}
	if configPath == "" {
		return res, nil
	}
	if err := os.MkdirAll(filepath.Dir(configPath), platform.DefaultDirMode); err != nil {
		return res, err
	}

	var target wizardtemplate.TargetSpec
	var resourceDir string
	var firstLinks map[string]state.NodeLink
	p.InUI(func() {
		target, resourceDir, firstLinks = p.model.Target, p.model.ResourceDir, build.WithoutMixinChanged(p.model.NodeLinks, p.model.MixinChangedTags)
	})

	rebuild := func() ([]byte, map[string]state.NodeLink, error) {
		if err := p.parseNodes(ac); err != nil {
			return nil, nil, err
		}
		snap := p.buildSnapshot()
		var text string
		var err error
		if noPromote {
			text, _, err = wizardbusiness.BuildFinalReportConfig(snap)
		} else {
			text, err = wizardbusiness.BuildRemoteConfig(snap)
		}
		if err != nil {
			return nil, nil, err
		}
		res.Rebuilt, res.LeftOut = true, wizardbusiness.LeftOutRules(config.BuildReportOf(snap.BuildReportGen))
		return []byte(text), build.WithoutMixinChanged(snap.NodeLinks, snap.MixinChangedTags), nil
	}

	disabler := p.draftDisabler()
	if !noPromote {
		p.InUI(func() {
			disabler.statePath = platform.GetWizardStatePathFor(ac.FileService.Layout.Data, p.ConfigTarget(), p.ConfigMachineID())
		})
	}
	in := core.RejectLoopInput{
		SingboxPath: ac.FileService.SingboxPath,
		ConfigPath:  configPath,
		NoPromote:   noPromote,
		FirstJSON:   []byte(first),
		FirstLinks:  firstLinks,
		Rebuild:     rebuild,
		Disabler:    disabler,
		Decide:      ac.CoreRejectDecideFn(),
		Progress:    composeRejectProgress(ac, progress),
		ForCheck:    remoteConfigForLocalCheck(target.Normalized().IsRemote(), resourceDir, target.SrsLocalDir, localCoreVersion(ac)),
	}
	if !target.Normalized().IsRemote() {
		in.ForCheck = ac.LocalCheckView()
	}
	out, err := core.RunRejectLoop(in)
	if err != nil {
		return res, err
	}
	if err := disabler.Commit(); err != nil {
		debuglog.ErrorLog("draft reject: disabled nodes not saved to state.json: %v", err)
	}
	publishDraftReject(ac, out)
	if len(out.AcceptedJSON) > 0 {
		res.Accepted = string(out.AcceptedJSON)
	}
	res.Disabled, res.Rejected = out.Disabled, disabler.rejected
	res.Promoted = out.Promoted
	res.CheckErr = out.CheckErr
	res.StoppedByHuman = out.StoppedByHuman
	return res, nil
}

// remoteConfigForLocalCheck — вид конфига удалённой машины для локального
// check: пути .srs ведут к нашим копиям, а ключи, которые локальное ядро
// отвергает по своей ОС, сняты. nil для local-цели — проверяется сам конфиг.
//
// Issue #161: tun.auto_redirect у Linux-цели ядро Windows/macOS отвергает
// на check («only supported on Linux»), хотя машина его примет. Проверка
// чужой ОС своим бинарём не может судить о свойствах хоста — такие ключи
// на время проверки снимаются, в бой уходит исходный конфиг.
//
// SPEC 189: конфиг собран под ядро машины, а проверяет его своё ядро. Ключи
// вне тел узлов, которых своё ядро не примет (`max_core` реестра: старая форма
// `lx.mtu_align` для машины на старом ядре), снимаются тем же гейтом под
// версию своего ядра. Узлы, которые своему ядру не по силам, на время проверки
// заменены заглушками (config.StubNodesForCheck).
func remoteConfigForLocalCheck(isRemote bool, resourceDir, srsLocalDir, localVersion string) func([]byte) []byte {
	if !isRemote {
		return nil
	}
	srs := localSrsPathsForCheck(resourceDir, srsLocalDir)
	stripHost := runtime.GOOS != "linux"
	return func(cfg []byte) []byte {
		if srs != nil {
			cfg = srs(cfg)
		}
		if stripHost {
			cfg = dropTunAutoRedirect(cfg)
		}
		// До гейта: он вернул бы узел в старую форму, а ключ, которого своё
		// ядро не знает, остался бы.
		return config.GateConfigJSONForCore(config.StubNodesForCheck(cfg, localVersion), localVersion)
	}
}

// localCoreVersion — версия своего ядра, которым идёт проверка; пусто, если
// не прочиталась.
func localCoreVersion(ac *core.AppController) string {
	v, err := ac.GetInstalledCoreVersion()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

// dropTunAutoRedirect снимает auto_redirect с tun-инбаундов. Конфиг без
// этого ключа (или неразбираемый) возвращается как был: отказ ядра на
// битом JSON — честный ответ check.
func dropTunAutoRedirect(cfg []byte) []byte {
	if !strings.Contains(string(cfg), `"auto_redirect"`) {
		return cfg
	}
	dec := json.NewDecoder(strings.NewReader(string(cfg)))
	dec.UseNumber()
	var root map[string]interface{}
	if err := dec.Decode(&root); err != nil {
		return cfg
	}
	inbounds, _ := root["inbounds"].([]interface{})
	changed := false
	for _, ib := range inbounds {
		m, ok := ib.(map[string]interface{})
		if !ok || m["type"] != "tun" {
			continue
		}
		if _, has := m["auto_redirect"]; has {
			delete(m, "auto_redirect")
			changed = true
		}
	}
	if !changed {
		return cfg
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return cfg
	}
	return out
}

// localSrsPathsForCheck — вид конфига удалённой машины для локального check.
//
// rule_set[].path такого конфига ведёт в каталог ресурсов НА МАШИНЕ
// (resourceDir + "/" + имя, см. core/build), и локальное ядро падает на
// «no such file» раньше, чем доходит до узлов. Те же файлы под теми же
// именами лежат у нас в srsLocalDir — на время проверки пути ведут туда.
// nil для local-цели: там пути и так наши.
func localSrsPathsForCheck(resourceDir, srsLocalDir string) func([]byte) []byte {
	if resourceDir == "" || srsLocalDir == "" {
		return nil
	}
	// Пути сравниваются в том виде, в каком лежат в JSON: у локального
	// каталога на Windows обратные слэши экранированы.
	from := `"` + jsonStringBody(resourceDir+"/")
	to := `"` + jsonStringBody(srsLocalDir+string(filepath.Separator))
	return func(cfg []byte) []byte {
		return []byte(strings.ReplaceAll(string(cfg), from, to))
	}
}

// jsonStringBody — строка в JSON-экранировании, без обрамляющих кавычек.
func jsonStringBody(s string) string {
	b, err := json.Marshal(s)
	if err != nil || len(b) < 2 {
		return s
	}
	return string(b[1 : len(b)-1])
}

func composeRejectProgress(ac *core.AppController, extra func(int)) func(int) {
	hook := ac.CoreRejectProgressFn()
	if hook == nil && extra == nil {
		return nil
	}
	return func(n int) {
		if hook != nil {
			hook(n)
		}
		if extra != nil {
			extra(n)
		}
	}
}

func publishDraftReject(ac *core.AppController, out core.RejectLoopResult) {
	if ac == nil || ac.EventBus == nil || len(out.Disabled) == 0 {
		return
	}
	nodes := make([]events.DisabledNode, 0, len(out.Disabled))
	for _, n := range out.Disabled {
		nodes = append(nodes, events.DisabledNode{
			SourceLabel: n.SourceLabel, Tag: n.Tag, Reason: n.Reason,
		})
	}
	ac.EventBus.Publish(events.Event{
		Kind: events.ConfigBuilt,
		Payload: events.ConfigBuiltPayload{
			OK:            out.Promoted,
			DisabledNodes: nodes,
		},
	})
}
