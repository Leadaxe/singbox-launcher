package core

// Стенд замера производительности на больших подписках (SPEC 197).
//
// Тест по умолчанию пропускается: корпуса подписок с реальными адресами в
// репозиторий не кладутся. Запуск:
//
//	LAUNCHER_PERF_SUBS=/path/to/subs \
//	LAUNCHER_PERF_OUT=/path/to/out \
//	go test ./core -run TestPerfStand -count=1 -v -timeout 30m
//
// LAUNCHER_PERF_SUBS — каталог с телами подписок (как их отдаёт провайдер,
// base64 или текст). LAUNCHER_PERF_CORPORA — состав корпусов,
// «имя=файл:кап,файл:кап;…» (по умолчанию M/L/XL ниже). LAUNCHER_PERF_RUNS —
// число повторов каждой фазы (лучший из N). LAUNCHER_PERF_BASE_STATE —
// state.json, из которого берутся правила, DNS и переменные (источники и
// Направления заменяются стендом); пусто — чистое состояние.
// LAUNCHER_PERF_PROFILE=1 — CPU-профиль каждой фазы в OUT/prof/.
//
// В OUT/<корпус>-<Dn>/ пишутся дампы для A/B «до и после»: nodes.json (итог
// разбора), config.json (итог сборки) и report.json (отчёт сборки) — правка
// корректна, только если они побайтно совпадают.

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/core/events"
	"singbox-launcher/core/services"
	"singbox-launcher/core/state"
	"singbox-launcher/core/template"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/paths"
	"singbox-launcher/internal/platform"
)

const perfDefaultCorpora = "M=09-github-26.txt:1200;L=09-github-26.txt:3000,37-github-sub.txt:700;XL=09-github-26.txt:3000,37-github-sub.txt:3000"

type perfSub struct {
	file string
	capN int
}

type perfCorpus struct {
	name string
	subs []perfSub
}

func parsePerfCorpora(spec string) ([]perfCorpus, error) {
	var out []perfCorpus
	for _, part := range strings.Split(spec, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("corpus %q: no name", part)
		}
		c := perfCorpus{name: part[:eq]}
		for _, s := range strings.Split(part[eq+1:], ",") {
			fc := strings.SplitN(s, ":", 2)
			ps := perfSub{file: fc[0]}
			if len(fc) == 2 {
				n, err := strconv.Atoi(fc[1])
				if err != nil {
					return nil, fmt.Errorf("corpus %q: cap %q", part, fc[1])
				}
				ps.capN = n
			}
			c.subs = append(c.subs, ps)
		}
		out = append(out, c)
	}
	return out, nil
}

var perfAllocSeq int

// perfPhase — замер одной фазы: лучшее время из N, аллокации последнего
// прогона, при включённом профиле — CPU-профиль всех N прогонов.
type perfPhase struct {
	t       *testing.T
	runs    int
	profDir string
	label   string
	lines   *[]string
}

func (p perfPhase) run(name string, fn func()) {
	p.t.Helper()
	var f *os.File
	if p.profDir != "" {
		var err error
		f, err = os.Create(filepath.Join(p.profDir, p.label+"-"+name+".cpu"))
		if err != nil {
			p.t.Fatal(err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			p.t.Fatal(err)
		}
	}
	best := time.Duration(-1)
	var allocBytes, allocs uint64
	for i := 0; i < p.runs; i++ {
		runtime.GC()
		var m0, m1 runtime.MemStats
		runtime.ReadMemStats(&m0)
		start := time.Now()
		fn()
		d := time.Since(start)
		runtime.ReadMemStats(&m1)
		if best < 0 || d < best {
			best = d
		}
		allocBytes = m1.TotalAlloc - m0.TotalAlloc
		allocs = m1.Mallocs - m0.Mallocs
	}
	if f != nil {
		pprof.StopCPUProfile()
		_ = f.Close()
		// Профиль аллокаций накопительный: фаза = разность с предыдущим
		// файлом (pprof -diff_base).
		runtime.GC()
		if af, err := os.Create(filepath.Join(p.profDir, fmt.Sprintf("%03d-%s-%s.alloc", perfAllocSeq, p.label, name))); err == nil {
			_ = pprof.Lookup("allocs").WriteTo(af, 0)
			_ = af.Close()
		}
		perfAllocSeq++
	}
	line := fmt.Sprintf("%-10s %-12s best=%8.1fms alloc=%7.1fMB mallocs=%9d", p.label, name, float64(best.Microseconds())/1000, float64(allocBytes)/1e6, allocs)
	p.t.Log(line)
	*p.lines = append(*p.lines, line)
}

// perfDirections — Направления стенда: D1 — одно шаблонное proxy-out с
// авто-двойником; D6 — плюс пять пользовательских selector'ов по флагам
// стран, каждый с авто-двойником.
func perfDirections(n int) []configtypes.Direction {
	dirs := []configtypes.Direction{{Tag: "proxy-out", Ref: configtypes.RefTemplate}}
	if n <= 1 {
		return dirs
	}
	flags := []struct{ tag, re string }{
		{"ru", "/🇷🇺/i"}, {"ca", "/🇨🇦/i"}, {"de", "/🇩🇪/i"}, {"lt", "/🇱🇹/i"}, {"nl", "/🇳🇱/i"},
	}
	for i := 0; i < n-1 && i < len(flags); i++ {
		dirs = append(dirs, configtypes.Direction{
			Tag:          "dir-" + flags[i].tag,
			Type:         "selector",
			Options:      map[string]interface{}{"interrupt_exist_connections": true},
			Filters:      map[string]interface{}{"tag": flags[i].re},
			AddOutbounds: []string{"direct-out", "proxy-out"},
			Auto:         &configtypes.DirectionAuto{URL: "@urltest_url", Interval: "@urltest_interval"},
		})
	}
	return dirs
}

func TestPerfStand(t *testing.T) {
	subsDir := os.Getenv("LAUNCHER_PERF_SUBS")
	outDir := os.Getenv("LAUNCHER_PERF_OUT")
	if subsDir == "" || outDir == "" {
		t.Skip("стенд замера: LAUNCHER_PERF_SUBS и LAUNCHER_PERF_OUT не заданы")
	}
	spec := os.Getenv("LAUNCHER_PERF_CORPORA")
	if spec == "" {
		spec = perfDefaultCorpora
	}
	corpora, err := parsePerfCorpora(spec)
	if err != nil {
		t.Fatal(err)
	}
	runs := 3
	if v, err := strconv.Atoi(os.Getenv("LAUNCHER_PERF_RUNS")); err == nil && v > 0 {
		runs = v
	}
	profDir := ""
	if os.Getenv("LAUNCHER_PERF_PROFILE") == "1" {
		profDir = filepath.Join(outDir, "prof")
		if err := os.MkdirAll(profDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dirVariants := []int{1, 6}
	if v := os.Getenv("LAUNCHER_PERF_DIRS"); v != "" {
		dirVariants = nil
		for _, s := range strings.Split(v, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(s))
			if err != nil {
				t.Fatal(err)
			}
			dirVariants = append(dirVariants, n)
		}
	}

	// Журнал — как в релизной сборке (Warn), в никуда: замер не должен
	// мерить терминал. LAUNCHER_PERF_LOG=verbose — уровень dev-сборки.
	prevLevel, prevOut := debuglog.GlobalLevel, log.Writer()
	debuglog.GlobalLevel = debuglog.LevelWarn
	if os.Getenv("LAUNCHER_PERF_LOG") == "verbose" {
		debuglog.GlobalLevel = debuglog.LevelVerbose
	}
	log.SetOutput(io.Discard)
	t.Cleanup(func() { debuglog.GlobalLevel = prevLevel; log.SetOutput(prevOut) })

	// Ядро — фиксированные версия и теги сборки, без запуска бинаря.
	prevVer, prevTags := config.CoreVersionProbe, config.CoreBuildTagsProbe
	config.CoreVersionProbe = func() string { return "1.14.2-lx.40" }
	config.CoreBuildTagsProbe = func() ([]string, map[string]string) {
		return strings.Split("with_gvisor,with_quic,with_dhcp,with_wireguard,with_utls,with_clash_api,with_naive_outbound,with_xhttp,with_awg,with_lx_command,with_lxd,with_openvpn,with_openconnect,with_lx_chain,with_tailscale", ","), nil
	}
	t.Cleanup(func() { config.CoreVersionProbe, config.CoreBuildTagsProbe = prevVer, prevTags })

	tplRaw, err := os.ReadFile(filepath.Join("..", "bin", "wizard_template.json"))
	if err != nil {
		t.Fatal(err)
	}
	td, err := template.ParseTemplateData(tplRaw)
	if err != nil {
		t.Fatal(err)
	}

	var base *state.State
	if p := os.Getenv("LAUNCHER_PERF_BASE_STATE"); p != "" {
		base, err = state.Load(p)
		if err != nil {
			t.Fatalf("base state: %v", err)
		}
	}

	var lines []string
	for _, c := range corpora {
		// ── A: разбор тел подписок ─────────────────────────────────────
		bodies := make([][]byte, len(c.subs))
		for i, s := range c.subs {
			raw, err := os.ReadFile(filepath.Join(subsDir, s.file))
			if err != nil {
				t.Fatal(err)
			}
			dec, err := subscription.DecodeSubscriptionContent(raw)
			if err != nil {
				t.Fatalf("%s: decode: %v", s.file, err)
			}
			bodies[i] = dec
		}
		mats := make([]*config.SubscriptionFetchMaterial, len(c.subs))
		ph := perfPhase{t: t, runs: runs, profDir: profDir, label: c.name, lines: &lines}
		ph.run("parse", func() {
			for i, s := range c.subs {
				m, err := config.MaterializeSubscriptionBody(fmt.Sprintf("sub-%d", i), bodies[i], nil, s.capN)
				if err != nil {
					t.Fatalf("%s: materialize: %v", s.file, err)
				}
				mats[i] = m
			}
		})

		for _, nd := range dirVariants {
			label := fmt.Sprintf("%s-D%d", c.name, nd)
			ph.label = label
			caseDir := filepath.Join(outDir, label)
			if err := os.MkdirAll(caseDir, 0o755); err != nil {
				t.Fatal(err)
			}

			// Каталог лаунчера: шаблон и состояние на диске.
			execDir := t.TempDir()
			binDir := filepath.Join(execDir, "bin")
			if err := os.MkdirAll(filepath.Join(binDir, "wizard_states"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(binDir, "wizard_template.json"), tplRaw, 0o644); err != nil {
				t.Fatal(err)
			}
			layout := paths.Layout{Data: paths.DataDir(execDir)}
			statePath := platform.GetWizardStatePath(layout.Data)
			bus := events.NewMemoryBus()
			ss := services.NewStateService()
			ss.EventBus = bus
			ac := &AppController{
				FileService:  &services.FileService{Layout: layout, ConfigPath: filepath.Join(binDir, "config.json")},
				StateService: ss,
				EventBus:     bus,
			}

			var s *state.State
			if base != nil {
				cp := *base
				s = &cp
			} else {
				s = state.New()
			}
			s.Sources = nil
			for i := range c.subs {
				src := state.NewSubscriptionSource(fmt.Sprintf("perf-%d", i), fmt.Sprintf("https://perf.invalid/sub-%d", i))
				src.ID = fmt.Sprintf("01PERFSUB%017d", i)
				state.MergeSubscriptionNodes(&src, &state.SubFetchMaterial{Nodes: mats[i].Nodes, Truncated: mats[i].Truncated}, true)
				s.Sources = append(s.Sources, src)
			}
			s.Directions = perfDirections(nd)
			if err := s.Save(statePath); err != nil {
				t.Fatal(err)
			}
			nodes := 0
			for _, src := range s.Sources {
				nodes += len(src.Nodes)
			}

			// ── E/I: сохранение и загрузка состояния ──────────────────
			ph.run("state.save", func() {
				if err := s.Save(statePath); err != nil {
					t.Fatal(err)
				}
			})
			var loaded *state.State
			ph.run("state.load", func() {
				loaded, err = state.Load(statePath)
				if err != nil {
					t.Fatal(err)
				}
			})

			// ── B/C: снимок узлов и сборка конфига ────────────────────
			var snap *build.ParsedCache
			var pres *config.OutboundGenerationResult
			ph.run("snapshot", func() {
				snap, pres, err = buildSnapshotFromState(loaded, layout, nil, td)
				if err != nil {
					t.Fatal(err)
				}
			})
			var res build.Result
			ph.run("buildconfig", func() {
				ctx := ac.buildContextFromState(loaded, snap, td)
				res, err = build.BuildConfig(ctx)
				if err != nil {
					t.Fatal(err)
				}
			})
			var report []byte
			ph.run("report", func() {
				gen := config.StartBuildReport()
				FeedBuildReportFromParser(gen, pres)
				FeedBuildReportFromFetchStatus(gen, loaded.Sources)
				FeedBuildReportFromSanitizer(gen, res.ExcludedSources)
				FeedBuildReportFromDetourStripped(gen, res.DetourStripped)
				FeedBuildReportFromGraphWarnings(gen, res.GraphWarnings)
				FeedBuildReportFromTemplate(gen, res.TemplateWarnings)
				config.FinishBuildReport(gen)
				entries, _, _ := config.BuildReport()
				report = perfReportDump(t, entries, pres, res)
			})
			// Холостой RebuildConfigIfDirty: маркеры чисты, кэш на месте —
			// цена вызова, который ничего не пишет.
			ph.run("rebuild.noop", func() {
				if err := ac.RebuildConfigIfDirty(); err != nil {
					t.Fatal(err)
				}
			})
			line := fmt.Sprintf("%-10s nodes=%d outbounds=%d config=%.2fMB", label, nodes, len(pres.OutboundsJSON), float64(len(res.ConfigJSON))/1e6)
			t.Log(line)
			lines = append(lines, line)

			// Дампы для A/B.
			nodesDump := make([][]state.Node, len(mats))
			for i := range mats {
				nodesDump[i] = mats[i].Nodes
			}
			nb, _ := json.MarshalIndent(nodesDump, "", " ")
			writePerfFile(t, filepath.Join(caseDir, "nodes.json"), nb)
			writePerfFile(t, filepath.Join(caseDir, "config.json"), res.ConfigJSON)
			writePerfFile(t, filepath.Join(caseDir, "report.json"), report)
			writePerfFile(t, filepath.Join(caseDir, "loaded.json"), perfLoadedDump(t, loaded))
			// Файл состояния — без отметки времени записи: она меняется от
			// прогона к прогону и сверке A/B не нужна.
			sb, _ := os.ReadFile(statePath)
			sb = regexp.MustCompile(`"updated_at": "[^"]*"`).ReplaceAll(sb, []byte(`"updated_at": ""`))
			writePerfFile(t, filepath.Join(caseDir, "state.json"), sb)
		}
	}
	writePerfFile(t, filepath.Join(outDir, "timings.txt"), []byte(strings.Join(lines, "\n")+"\n"))
}

// perfReportDump — отчёт сборки и диагностика прогона в стабильной форме.
func perfReportDump(t *testing.T, gen interface{}, pres *config.OutboundGenerationResult, res build.Result) []byte {
	t.Helper()
	warns := append([]string(nil), res.Validation.Warnings...)
	sort.Strings(warns)
	out := map[string]interface{}{
		"report":            gen,
		"parser":            pres,
		"validation_errors": res.Validation.Errors,
		"validation_warns":  warns,
		"excluded":          res.ExcludedSources,
		"detour_stripped":   res.DetourStripped,
		"graph_warnings":    res.GraphWarnings,
		"template_warnings": res.TemplateWarnings,
	}
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		t.Fatalf("report dump: %v", err)
	}
	return b
}

// perfLoadedDump — узлы состояния после Load: тело, предупреждения и
// различие «не считали» (nil) / «посчитан, чист» ([]), которое marshal
// состояния стирает.
func perfLoadedDump(t *testing.T, s *state.State) []byte {
	t.Helper()
	type row struct {
		Tag         string              `json:"tag"`
		Kind        string              `json:"kind"`
		WarningsNil bool                `json:"warnings_nil"`
		Warnings    []state.NodeWarning `json:"warnings"`
		Body        json.RawMessage     `json:"body,omitempty"`
		Disabled    bool                `json:"disabled,omitempty"`
	}
	var rows []row
	add := func(n *state.Node) {
		rows = append(rows, row{Tag: n.Tag, Kind: string(n.Kind), WarningsNil: n.Warnings == nil, Warnings: n.Warnings, Body: n.Body, Disabled: !n.Enabled})
	}
	for i := range s.Sources {
		add(&s.Sources[i].Node)
		for j := range s.Sources[i].Nodes {
			add(&s.Sources[i].Nodes[j])
		}
	}
	b, err := json.MarshalIndent(rows, "", " ")
	if err != nil {
		t.Fatalf("loaded dump: %v", err)
	}
	return b
}

func writePerfFile(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
