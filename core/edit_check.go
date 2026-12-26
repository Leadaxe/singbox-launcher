// File edit_check.go — проверка правки ядром ДО записи (Debug API).
//
// Правка со свободным телом (DNS, правило, цепочка, сервер) может сделать весь
// конфиг негодным: состояние сохранено, а ни одно следующее изменение до
// config.json не доходит. Поэтому конфиг собирается из состояния с правкой в
// памяти и проверяется тем же циклом, что у сборки (rebuild_corereject.go), и
// виноватая правка не записывается.
package core

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"singbox-launcher/core/build"
	"singbox-launcher/core/debugapi"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
)

// coreCheckRun — запуск `sing-box check`; тест подставляет сюда своё ядро.
var coreCheckRun = validateConfigViaSingBox

// acceptedFor — сколько верить итогу проверки правки.
const acceptedFor = time.Minute

// acceptedConfig — конфиг, который ядро только что приняло при проверке правки:
// сборка, которая идёт сразу за записью, тот же файл второй раз не проверяет.
type acceptedConfig struct {
	mu   sync.Mutex
	sum  [sha256.Size]byte
	core string
	at   time.Time
}

// coreStamp — какой файл ядра проверял; "" — файла нет.
func coreStamp(singbox string) string {
	fi, err := os.Stat(singbox)
	if singbox == "" || err != nil {
		return ""
	}
	return fmt.Sprintf("%s %d %d", singbox, fi.Size(), fi.ModTime().UnixNano())
}

func (a *acceptedConfig) put(sum [sha256.Size]byte, core string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sum, a.core, a.at = sum, core, time.Now()
}

// once — check, который принимает запомненный конфиг без запуска ядра. Запомненное
// достаётся одной сборке и ненадолго: потом могли смениться файлы наборов правил.
func (a *acceptedConfig) once(check checkFunc) checkFunc {
	a.mu.Lock()
	sum, core, at := a.sum, a.core, a.at
	a.core = ""
	a.mu.Unlock()
	if core == "" || time.Since(at) > acceptedFor {
		return check
	}
	return func(singbox, configPath string) error {
		if data, err := os.ReadFile(configPath); err == nil && sha256.Sum256(data) == sum && coreStamp(singbox) == core {
			return nil
		}
		return check(singbox, configPath)
	}
}

// editTrial — чем кончилась сборка состояния в памяти.
type editTrial struct {
	outcome coreRejectOutcome
	// disabled — узлы, которые ядро отвергло.
	disabled []CoreRejection
	// last — последний конфиг, показанный ядру.
	last [sha256.Size]byte
}

// CheckStateEdit — отвергло бы ядро этого компьютера конфиг из after, приняв
// конфиг из before. nil — правку сохранять: ядро её приняло, ядра нет, оно не
// ответило, конфиг не собирается или прежний отвергался тоже.
func (ac *AppController) CheckStateEdit(before func() (*state.State, error), after *state.State) *debugapi.EditRefusal {
	if ac == nil || ac.FileService == nil || coreStamp(ac.FileService.SingboxPath) == "" {
		return nil
	}
	ac.awaitTemplateRefresh()
	td, _, err := ac.loadTemplateForBuild(ac.FileService.Layout)
	if err != nil {
		return nil
	}
	now, err := ac.tryState(after, td, true)
	if err != nil {
		debuglog.InfoLog("edit check: the config is not built, the edit is saved unchecked: %v", err)
		return nil
	}
	if now.outcome.Promoted && len(now.disabled) == 0 {
		ac.accepted.put(now.last, coreStamp(ac.FileService.SingboxPath))
		return nil
	}
	var timeout *CoreCheckTimeoutError
	if errors.As(now.outcome.CheckErr, &timeout) {
		return nil
	}
	old, err := before()
	if err != nil {
		return nil
	}
	was, err := ac.tryState(old, td, false)
	if err != nil || !was.outcome.Promoted {
		return nil
	}
	known := map[state.NodeLink]bool{}
	for _, d := range was.disabled {
		known[d.Link] = true
	}
	for _, d := range now.disabled {
		if !known[d.Link] {
			return &debugapi.EditRefusal{Node: d.Link.Tag, Reason: d.Reason}
		}
	}
	if now.outcome.Promoted {
		return nil
	}
	return &debugapi.EditRefusal{Reason: coreRefusalText(now.outcome.CheckErr)}
}

// tryState собирает и проверяет конфиг из копии s; ни state.json, ни config.json,
// ни отчёт сборки не меняются. fetch — докачать недостающие наборы правил, как
// сделает сборка: без файла правило выпало бы непроверенным.
func (ac *AppController) tryState(s *state.State, td *template.TemplateData, fetch bool) (editTrial, error) {
	var out editTrial
	raw, err := s.MarshalV8()
	if err != nil {
		return out, err
	}
	if s, err = state.Parse(raw); err != nil {
		return out, err
	}
	if fetch {
		ac.ensureMissingRuleSets(s, td)
	}
	layout := ac.FileService.Layout
	round := func() (buildRound, error) {
		s.RefreshParserConfig()
		nodes, parsed, err := buildSnapshotFromState(s, layout, nil, td)
		if err != nil {
			return buildRound{}, err
		}
		res, err := build.Build(stateBuildInputs(s, nodes, td, layout.Data))
		if err != nil {
			return buildRound{}, err
		}
		return buildRound{ConfigJSON: res.ConfigJSON, NodeLinks: build.WithoutMixinChanged(stateNodeLinks(parsed), res.MixinChangedTags)}, nil
	}
	first, err := round()
	if err != nil {
		return out, err
	}
	disabler := &savedStateDisabler{s: s}
	loop := &coreRejectLoop{
		check: func(singbox, configPath string) error {
			if data, err := os.ReadFile(configPath); err == nil {
				out.last = sha256.Sum256(data)
			}
			return coreRejectCheck(singbox, configPath)
		},
		singbox:    ac.FileService.SingboxPath,
		configPath: ac.FileService.ConfigPath,
		disabler:   disabler,
		noPromote:  true,
		forCheck:   ac.LocalCheckView(),
	}
	out.outcome, err = loop.run(first, round)
	out.disabled = disabler.disabled
	return out, err
}

// coreRefusalText — слова ядра без префикса журнала и пути проверяемого файла.
func coreRefusalText(err error) string {
	if err == nil {
		return ""
	}
	text := lastCoreFatal(err.Error())
	if text == "" {
		text = strings.TrimSpace(err.Error())
	}
	if rest := strings.TrimPrefix(text, "decode config at "); rest != text {
		// Имя кандидата — writeCandidate: `…config.json.candidate-<число>: `.
		if at := strings.Index(rest, candidateConfigSuffix+"-"); at >= 0 {
			if end := strings.Index(rest[at:], ": "); end >= 0 {
				return rest[at+end+2:]
			}
		}
	}
	return text
}

// checkConfigBytes — проверить data отдельным файлом рядом с config.json.
func checkConfigBytes(check checkFunc, singbox, configPath string, data []byte) error {
	candidate, err := writeCandidate(configPath, data)
	if err != nil {
		return err
	}
	defer removeCandidate(candidate)
	return check(singbox, candidate)
}
