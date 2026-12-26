// File rebuild_corereject.go — страховка «ядро отвергло узел → авто-выключение»
// (SPEC 132, норма contract/docs/PARSING_PRINCIPLES.md §9).
//
// # Что тут происходит
//
// Ядро проверяет конфиг ЦЕЛИКОМ и на первом же неприемлемом узле отказывается
// стартовать вовсе: одна строка в одном узле подписки оставляет без связи все
// остальные. Дублировать грамматики ядра в клиенте нельзя — копия расходится
// с ним на бампе пина и начинает резать ГОДНЫЕ узлы. Поэтому поверх дешёвых
// проверок реестра стоит общий второй эшелон: ядро назвало узел → приложение
// выключает ЭТОТ узел → пересборка → снова `check`.
//
// # Кандидат вместо «записал и проверил»
//
// До SPEC 132 `config.json` писался на диск и проверялся ПОСЛЕ: битый конфиг
// оставался лежать, и ядро могло стартовать на заведомо отвергнутом файле.
// Теперь собранный конфиг сначала становится файлом-КАНДИДАТОМ рядом с
// `config.json` (тот же каталог: `os.Rename` через границу файловых систем не
// атомарен, а относительные пути внутри конфига обязаны резолвиться так же),
// и `config.json` заменяется ТОЛЬКО тем, что ядро приняло.
//
// Инвариант: в `config.json` попадает только конфиг, принятый ядром.
//
// # Почему цикл конечен
//
// Каждый круг обязан выключить НОВЫЙ узел. Круг, на котором выключить нечего
// — ошибка не про узел, тег не сопоставился, тот же тег назван повторно, —
// цикл прерывает (PARSING_PRINCIPLES §9.5, три нормативных запрета). Плюс жёсткие пределы
// §Пределы ниже.
//
// # Чего тут НЕТ
//
// Перебором виновника не ищут: выключать узлы по очереди, пока конфиг не
// заработает, — гадание, а не диагностика. Узел не чинят, только исключают.
//
// go1.20-совместимо (Win7-джоба): без slices/maps/min/max/clear.
package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"singbox-launcher/core/build"
	"singbox-launcher/core/config"
	"singbox-launcher/core/corereject"
	"singbox-launcher/core/events"
	"singbox-launcher/core/mixin"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/platform"
)

// Пределы цикла.
const (
	// coreRejectAskAfter — сколько узлов страховка выключает молча, прежде
	// чем спросить человека (решение владельца: 10 кругов).
	coreRejectAskAfter = 10

	// coreRejectHardCap — жёсткий потолок для входов БЕЗ человека
	// (автообновление подписок, API `/action/rebuild-config`, pre-start без
	// UI). Спросить там некого, а подписка на 500 узлов с пачкой негодных
	// должна собраться сама — поэтому фоновый вход идёт дальше молча, но не
	// бесконечно: 200 кругов заведомо больше любой реальной пачки и
	// заведомо конечны.
	coreRejectHardCap = 200

	// daemonRejectStartCap — сколько узлов асинхронный путь демона
	// (ApplyError 422 / FATAL) выключает за один заход Start/Restart.
	// У цикла есть coreRejectHardCap; у потока статусов своего потолка не
	// было — без него пара «применили → FATAL → выключили → применили»
	// крутилась бы бесконечно.
	daemonRejectStartCap = 10 //nolint:unused // читается только в backend_daemon_darwin.go (//go:build darwin)
)

// candidateConfigSuffix — имя файла-кандидата: `<config>.candidate-<случайный
// хвост>`. Хвост обязателен: сборка, превью Final и Save машины могут идти
// одновременно, и с общим именем одна подменила бы файл другой между `check`
// и заменой. НЕ `.tmp`: так зовётся
// промежуточный файл обычной атомарной записи (atomicWriteConfig), и путать
// их нельзя — уборка одного снесла бы другой.
const candidateConfigSuffix = ".candidate"

// staleCandidateAge — кандидат старше этого срока остался от оборванного
// процесса: живой существует не дольше одной проверки (coreCheckTimeout).
const staleCandidateAge = time.Hour

// CoreRejectedNode — узел, выключенный страховкой: что показать человеку.
type CoreRejectedNode struct {
	// SourceLabel — подпись источника, которому узел принадлежит ("" — не
	// определён).
	SourceLabel string
	// Tag — ФИНАЛЬНЫЙ тег, которым узел назвало ядро.
	Tag string
	// Reason — дословный текст ядра.
	Reason string
}

// coreRejectDecider — вопрос человеку на пределе: продолжать ли проверку.
//
// Интерфейсом-колбэком, а не диалогом внутри: цикл живёт в общей функции
// сборки и о UI не знает, а входов у него пять, и у трёх из них спрашивать
// некого. nil = «фоновый вход»: идём дальше молча до жёсткого потолка.
type coreRejectDecider func(disabled int) (keepChecking bool)

// coreRejectProgress — ход цикла для строки состояния («Checking servers…
// (%d disabled)»). nil — никто не смотрит.
type coreRejectProgress func(disabled int)

// NodeDisabler — «выключатель» узла: узкий шов между циклом и хранилищем.
//
// Две реализации, цикл о разнице не знает: savedStateDisabler над
// сохранённым state и адаптер черновика Конфигуратора
// (draftDisabler).
type NodeDisabler interface {
	// Disable выключает узел по ссылке и записывает причину.
	// false = узел не найден либо уже выключен этой же причиной — цикл на
	// таком круге обязан остановиться.
	Disable(link state.NodeLink, reason string) bool
	// Commit закрепляет выключения (для state — запись state.json).
	Commit() error
	// Label — подпись источника узла, для списка выключенных.
	Label(link state.NodeLink) string
}

// savedStateDisabler — реализация над СОХРАНЁННЫМ состоянием.
//
// Держит загруженный state в памяти весь проход: круг цикла правит его и
// пересобирает конфиг из него же, а на диск выключения уходят один раз.
//
// Записывается не этот снимок: проверка идёт минутами и может ждать ответа
// человека, и настройки за это время сохраняют. Commit переносит отметки в
// текущее состояние по адресам узлов.
type savedStateDisabler struct {
	s    *state.State
	path string
	// disabled — выключенные узлы; пусто — файл не трогаем вовсе.
	disabled []CoreRejection
}

// CoreRejection — адрес узла, причина ядра и тело, о котором она сказана.
type CoreRejection struct {
	Link   state.NodeLink
	Reason string
	Body   []byte
}

func (d *savedStateDisabler) Disable(link state.NodeLink, reason string) bool {
	_, node := state.FindNodeByLink(d.s.Sources, link)
	if node == nil {
		return false
	}
	if !node.SetCoreRejected(reason) {
		return false
	}
	d.disabled = append(d.disabled, CoreRejection{Link: link, Reason: reason, Body: node.Body})
	return true
}

func (d *savedStateDisabler) Commit() error { return SaveCoreRejections(d.path, d.disabled) }

// SaveCoreRejections выключает отвергнутые узлы в состоянии path — в том, что
// лежит на диске сейчас. Пустой список файла не трогает.
func SaveCoreRejections(path string, list []CoreRejection) error {
	if len(list) == 0 {
		return nil
	}
	return state.Update(path, func(cur *state.State) error {
		if !ApplyCoreRejections(cur, list) {
			return state.ErrUnchanged
		}
		return nil
	})
}

// ApplyCoreRejections выключает отвергнутые узлы в cur. true — что-то
// изменилось.
func ApplyCoreRejections(cur *state.State, list []CoreRejection) bool {
	changed := false
	for _, n := range list {
		_, node := state.FindNodeByLink(cur.Sources, n.Link)
		// Узел удалили или правили, пока шла проверка: ядро отвергло не
		// то тело, что лежит в состоянии сейчас.
		if node == nil || !state.BodiesEquivalent(node.Body, n.Body) {
			debuglog.InfoLog("corereject: %q changed during the check, left as is", n.Link.Tag)
			continue
		}
		if node.SetCoreRejected(n.Reason) {
			changed = true
		}
	}
	return changed
}

func (d *savedStateDisabler) Label(link state.NodeLink) string {
	src, _ := state.FindNodeByLink(d.s.Sources, link)
	return state.SourceLabel(src)
}

// writeCandidate пишет кандидата РЯДОМ с config.json под именем, которого нет
// ни у кого больше. Убирает его вызывающий (removeCandidate).
func writeCandidate(configPath string, data []byte) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(configPath), filepath.Base(configPath)+candidateConfigSuffix+"-*")
	if err != nil {
		return "", fmt.Errorf("write candidate: %w", err)
	}
	p := f.Name()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		// CreateTemp даёт 0600, а кандидат станет config.json.
		err = os.Chmod(p, platform.DefaultFileMode)
	}
	if err != nil {
		removeCandidate(p)
		return "", fmt.Errorf("write candidate: %w", err)
	}
	return p, nil
}

// removeStaleCandidates убирает кандидатов, оставшихся от оборванного процесса.
func removeStaleCandidates(configPath string) {
	dir := filepath.Dir(configPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return // каталога нет — и убирать нечего
	}
	prefix := filepath.Base(configPath) + candidateConfigSuffix
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) < staleCandidateAge {
			continue
		}
		removeCandidate(filepath.Join(dir, e.Name()))
	}
}

// promoteCandidate — атомарная замена config.json кандидатом.
//
// Переименование в пределах одного каталога атомарно: в худшем случае (сбой,
// потеря питания) на диске остаётся целый предыдущий config.json, и
// работающее ядро продолжает на нём.
func promoteCandidate(candidate, configPath string) error {
	if err := platform.ReplaceFile(candidate, configPath); err != nil {
		return fmt.Errorf("promote candidate: %w", err)
	}
	return nil
}

// removeCandidate — уборка за собой, best-effort.
func removeCandidate(path string) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		debuglog.WarnLog("corereject: candidate %s not removed: %v", path, err)
	}
}

// checkFunc — проверка конфига ядром. Переменной, а не прямым вызовом:
// тест цикла подставляет сюда сценарий отказов вместо запуска `sing-box`
// (один комплексный тест на цикл — политика проверок кампании).
//
// Возврат nil = конфиг принят ЛИБО проверять было нечем (бинаря нет,
// graceful skip): различие видно вызывающему по checkAvailable.
type checkFunc func(singboxPath, configPath string) error

// coreRejectLoop — вход цикла страховки.
//
// rebuild(s) пересобирает конфиг из ПЕРЕДАННОГО состояния и отдаёт готовый
// JSON вместе с картой «финальный тег → узел состояния». Круг цикла = один
// её вызов после выключения очередного узла.
type coreRejectLoop struct {
	check      checkFunc
	singbox    string
	configPath string
	disabler   NodeDisabler
	decide     coreRejectDecider
	progress   coreRejectProgress
	// noPromote — не заменять config.json (превью Final: кандидат только
	// для check, боевой файл не трогаем).
	noPromote bool
	// forCheck — вид конфига, который уходит на check, если проверять сам
	// конфиг нельзя: у конфига удалённой машины rule_set[].path ведёт в ЕЁ
	// файловую систему, и локальное ядро такой файл не откроет. На check
	// идёт вид с нашими путями, в бой — исходный конфиг. nil = проверяется
	// сам конфиг.
	forCheck func([]byte) []byte
}

// coreRejectOutcome — итог прохода.
type coreRejectOutcome struct {
	// Promoted — config.json заменён принятым конфигом.
	Promoted bool
	// Disabled — узлы, выключенные этим проходом, в порядке выключения.
	Disabled []CoreRejectedNode
	// CheckErr — последний отказ ядра, если цикл кончился отказом. nil при
	// Promoted.
	CheckErr error
	// StoppedByHuman — человек нажал Stop в диалоге предела.
	StoppedByHuman bool
	// Rounds — сколько раз собирался конфиг (диагностика).
	Rounds int
}

// buildRound — результат одной сборки: готовый конфиг и карта тегов.
type buildRound struct {
	ConfigJSON []byte
	// NodeLinks — финальный тег → узел состояния. Строит СБОРКА, которая эти
	// теги и выдала: пересчитать путь снаружи нельзя (тег-политика с
	// переменными и суффикс уникализации раскрываются только эмиссией) —
	// PARSING_PRINCIPLES §9.3.
	NodeLinks map[string]state.NodeLink
}

// run прогоняет цикл: проверить кандидата → при отказе, назвавшем узел,
// выключить его и пересобрать → повторить.
//
// first — уже собранный конфиг первого круга (сборку делает вызывающий: у
// него на руках весь конвейер отчёта). rebuild зовётся только со второго
// круга, после выключения узла.
func (l *coreRejectLoop) run(first buildRound, rebuild func() (buildRound, error)) (coreRejectOutcome, error) {
	var out coreRejectOutcome
	round := first
	limit := coreRejectAskAfter
	unlimited := false
	// Теги, уже названные ядром: повторно названный тег прекращает
	// автоматику (PARSING_PRINCIPLES §9.5 запрет 3) — иначе цикл перестаёт быть конечным.
	named := make(map[string]bool, 8)
	removeStaleCandidates(l.configPath)

	for {
		out.Rounds++
		checkJSON := round.ConfigJSON
		if l.forCheck != nil {
			checkJSON = l.forCheck(round.ConfigJSON)
		}
		candidate, err := writeCandidate(l.configPath, checkJSON)
		if err != nil {
			return out, err
		}
		checkErr := l.check(l.singbox, candidate)
		if checkErr == nil {
			// Принят (или проверять было нечем — graceful skip, §5А SPEC 132:
			// страховка тогда не действует, запись идёт как раньше).
			if l.noPromote {
				removeCandidate(candidate)
				out.Promoted = true
				return out, nil
			}
			if l.forCheck != nil {
				// Проверялся вид с подменёнными путями — в бой идёт исходный.
				if err := os.WriteFile(candidate, round.ConfigJSON, platform.DefaultFileMode); err != nil {
					removeCandidate(candidate)
					return out, fmt.Errorf("write candidate: %w", err)
				}
			}
			if err := promoteCandidate(candidate, l.configPath); err != nil {
				removeCandidate(candidate)
				return out, err
			}
			out.Promoted = true
			return out, nil
		}
		// Отказ: кандидат больше не нужен ни в одной ветке ниже.
		removeCandidate(candidate)
		out.CheckErr = checkErr

		// Отправленный конфиг — тот, что видело ядро: для формы
		// декодирования индекс сопоставляется по его массивам (§9.3).
		rej, named2, stop := l.nextVictim(checkErr, round.NodeLinks, checkJSON, named)
		if stop {
			return out, nil
		}
		named = named2

		// Предел: спросить человека. Фоновый вход (decide == nil) идёт
		// дальше молча — до жёсткого потолка.
		if !unlimited && len(out.Disabled) >= limit {
			if l.decide == nil {
				if len(out.Disabled) >= coreRejectHardCap {
					debuglog.WarnLog("corereject: hard cap of %d disabled nodes reached — stopping", coreRejectHardCap)
					return out, nil
				}
				// Потолок ещё не достигнут: продолжаем, следующий вопрос —
				// через тот же шаг.
				limit += coreRejectAskAfter
			} else if l.decide(len(out.Disabled)) {
				unlimited = true // Keep checking снимает предел до конца прохода
			} else {
				out.StoppedByHuman = true
				return out, nil
			}
		}

		if !l.disabler.Disable(rej.link, rej.reason) {
			// Узел не нашёлся либо уже выключен этой же причиной: круг не
			// выключил НИЧЕГО нового, и цикл обязан остановиться.
			debuglog.WarnLog("corereject: tag %q named again but nothing was disabled — stopping", rej.tag)
			return out, nil
		}
		out.Disabled = append(out.Disabled, CoreRejectedNode{
			SourceLabel: l.disabler.Label(rej.link),
			Tag:         rej.tag,
			Reason:      rej.reason,
		})
		debuglog.WarnLog("corereject: the core rejected node %q — turned off (%s)", rej.tag, rej.reason)
		if l.progress != nil {
			l.progress(len(out.Disabled))
		}

		next, err := rebuild()
		if err != nil {
			return out, err
		}
		round = next
	}
}

type coreRejectVictim struct {
	link   state.NodeLink
	tag    string
	reason string
}

// nextVictim разбирает отказ ядра и находит узел, который он называет.
//
// stop=true — автоматики нет: ошибка не про узел, тег без узла, или тот же
// тег назван повторно. Во всех трёх случаях config.json НЕ заменяется, и
// вызывающий ведёт себя как раньше (диалог, ConfigStale остаётся).
func (l *coreRejectLoop) nextVictim(
	checkErr error,
	links map[string]state.NodeLink,
	sent []byte,
	named map[string]bool,
) (coreRejectVictim, map[string]bool, bool) {
	tags := make(map[string]bool, len(links))
	for tag := range links {
		tags[tag] = true
	}
	rej, ok := corereject.ParseSent(checkErr.Error(), corereject.TagsOf(tags), corereject.SentConfigFromJSON(sent))
	if !ok {
		debuglog.InfoLog("corereject: the core error does not name a node of ours — no automatic action")
		return coreRejectVictim{}, named, true
	}
	rej = blameChain(func(cfg []byte) error { return checkConfigBytes(l.check, l.singbox, l.configPath, cfg) },
		sent, rej, corereject.TagsOf(tags), true)
	if named[rej.Tag] {
		debuglog.WarnLog("corereject: tag %q named twice — stopping (PARSING_PRINCIPLES §9.5)", rej.Tag)
		return coreRejectVictim{}, named, true
	}
	link, has := links[rej.Tag]
	if !has || link.Tag == "" {
		// Цепочку, которая испортила сервер, изменил миксин: выключать нечего.
		return coreRejectVictim{}, named, true
	}
	named[rej.Tag] = true
	return coreRejectVictim{link: link, tag: rej.Tag, reason: strings.TrimSpace(rej.Text)}, named, false
}

// coreRejectCheck — боевая проверка кандидата. Отдельной функцией, чтобы
// цикл держал её переменной поля и тест подставлял сценарий вместо запуска
// ядра.
func coreRejectCheck(singboxPath, configPath string) error {
	return coreCheckRun(singboxPath, configPath)
}

// stateNodeLinks — карта «финальный тег → узел состояния» из результата
// эмиссии (SPEC 132, PARSING_PRINCIPLES §9.3).
//
// Перевод формы, а не пересчёт: карту строит сама эмиссия, потому что только
// она знает раскрытую тег-политику и суффикс глобальной уникализации.
func stateNodeLinks(res *config.OutboundGenerationResult) map[string]state.NodeLink {
	if res == nil || len(res.NodeLinks) == 0 {
		return nil
	}
	out := make(map[string]state.NodeLink, len(res.NodeLinks))
	for tag, link := range res.NodeLinks {
		out[tag] = state.NodeLink{FolderID: link.FolderID, Tag: link.Tag}
	}
	return out
}

// coreRejectedPayload — список выключенных в форму события.
func coreRejectedPayload(in []CoreRejectedNode) []events.DisabledNode {
	if len(in) == 0 {
		return nil
	}
	out := make([]events.DisabledNode, 0, len(in))
	for _, n := range in {
		out = append(out, events.DisabledNode{
			SourceLabel: n.SourceLabel, Tag: n.Tag, Reason: n.Reason,
		})
	}
	return out
}

// coreRejectDecider — кого спрашивать на пределе.
//
// Колбэк ставит UI (волна 5, `ui/core_rejected_notice.go`), и гейт «есть ли
// кого спрашивать» стоит ВНУТРИ него: цикл один на все входы, и различить
// нажатие Start от ночного автообновления подписок он не может — а UI может,
// по видимости главного окна.
//
// nil (UI не поставил колбэк вовсе — headless-сборка, тесты, ранний старт до
// NewApp) = поведение фонового входа: идём дальше молча до жёсткого потолка
// coreRejectHardCap. Решение по умолчанию для фоновых входов остаётся таким и
// после волны UI: подписка на 500 узлов с пачкой негодных обязана собраться
// ночью сама, а спросить там некого (§10.4 SPEC 132).
func (ac *AppController) coreRejectDecider() coreRejectDecider {
	if ac == nil {
		return nil
	}
	ac.coreRejectHooksMu.Lock()
	defer ac.coreRejectHooksMu.Unlock()
	hook := ac.coreRejectDecideHook
	if hook == nil {
		return nil
	}
	return func(disabled int) bool { return hook(disabled, nil) }
}

// rebuildDecider — тот же вопрос для сборки config.json: пока ответа нет,
// чужие сборки не ждут (rebuildGate), а Stop вопрос снимает. cancelled — был
// ли он снят.
func (ac *AppController) rebuildDecider() (decide coreRejectDecider, cancelled func() bool) {
	ac.coreRejectHooksMu.Lock()
	hook := ac.coreRejectDecideHook
	ac.coreRejectHooksMu.Unlock()
	wasCancelled := false
	cancelled = func() bool { return wasCancelled }
	if hook == nil {
		return nil, cancelled
	}
	return func(disabled int) bool {
		question := ac.rebuildGate.ask()
		ac.notifyStartPhase()
		keep := hook(disabled, question)
		ac.rebuildGate.answered()
		ac.notifyStartPhase()
		select {
		case <-question:
			wasCancelled = true
			return false
		default:
			return keep
		}
	}, cancelled
}

// coreRejectProgress — строка состояния «Checking servers… (%d disabled)»
// (§6.3 SPEC 132). Ставит UI; nil — никто не смотрит.
func (ac *AppController) coreRejectProgress() coreRejectProgress {
	if ac == nil {
		return nil
	}
	ac.coreRejectHooksMu.Lock()
	defer ac.coreRejectHooksMu.Unlock()
	return ac.coreRejectProgressHook
}

// SetCoreRejectDecider отдаёт циклу вопрос человеку на пределе (§6.2).
//
// Зовётся из UI один раз на сборке приложения. Под мьютексом: ставится из
// UI-потока, читается из фоновой горутины сборки. Закрытие cancelled значит,
// что ответ больше не нужен: fn убирает диалог и возвращается. nil — вопрос не
// отменяется.
func (ac *AppController) SetCoreRejectDecider(fn func(disabled int, cancelled <-chan struct{}) bool) {
	if ac == nil {
		return
	}
	ac.coreRejectHooksMu.Lock()
	defer ac.coreRejectHooksMu.Unlock()
	ac.coreRejectDecideHook = fn
}

// SetCoreRejectProgress отдаёт циклу колбэк хода (§6.3).
func (ac *AppController) SetCoreRejectProgress(fn func(disabled int)) {
	if ac == nil {
		return
	}
	ac.coreRejectHooksMu.Lock()
	defer ac.coreRejectHooksMu.Unlock()
	if fn == nil {
		ac.coreRejectProgressHook = nil
		return
	}
	ac.coreRejectProgressHook = coreRejectProgress(fn)
}

// RejectLoopInput — вход общего цикла для черновика Конфигуратора
// (Final и remote-Save). Боевой rebuild собирает loop сам.
type RejectLoopInput struct {
	SingboxPath string
	ConfigPath  string
	NoPromote   bool
	FirstJSON   []byte
	FirstLinks  map[string]state.NodeLink
	Rebuild     func() ([]byte, map[string]state.NodeLink, error)
	Disabler    NodeDisabler
	Decide      func(disabled int) bool
	Progress    func(disabled int)
	// ForCheck — см. coreRejectLoop.forCheck; nil = проверяется сам конфиг.
	ForCheck func([]byte) []byte
}

// RejectLoopResult — итог прохода для вызывающего вне core.
type RejectLoopResult struct {
	AcceptedJSON   []byte
	Disabled       []CoreRejectedNode
	Promoted       bool
	CheckErr       error
	StoppedByHuman bool
}

// RunRejectLoop гоняет тот же цикл, что и боевая сборка, с чужим выключателем.
func RunRejectLoop(in RejectLoopInput) (RejectLoopResult, error) {
	if in.Disabler == nil {
		return RejectLoopResult{}, fmt.Errorf("reject loop: no disabler")
	}
	if in.ConfigPath == "" {
		return RejectLoopResult{}, fmt.Errorf("reject loop: empty config path")
	}
	loop := &coreRejectLoop{
		check:      coreRejectCheck,
		singbox:    in.SingboxPath,
		configPath: in.ConfigPath,
		disabler:   in.Disabler,
		noPromote:  in.NoPromote,
		forCheck:   in.ForCheck,
	}
	if in.Decide != nil {
		loop.decide = coreRejectDecider(in.Decide)
	}
	if in.Progress != nil {
		loop.progress = coreRejectProgress(in.Progress)
	}
	lastJSON := in.FirstJSON
	rebuild := func() (buildRound, error) {
		if in.Rebuild == nil {
			return buildRound{}, fmt.Errorf("reject loop: rebuild not provided")
		}
		next, links, err := in.Rebuild()
		if err != nil {
			return buildRound{}, err
		}
		lastJSON = next
		return buildRound{ConfigJSON: next, NodeLinks: links}, nil
	}
	out, err := loop.run(buildRound{ConfigJSON: in.FirstJSON, NodeLinks: in.FirstLinks}, rebuild)
	return RejectLoopResult{
		AcceptedJSON:   lastJSON,
		Disabled:       out.Disabled,
		Promoted:       out.Promoted,
		CheckErr:       out.CheckErr,
		StoppedByHuman: out.StoppedByHuman,
	}, err
}

// CoreRejectDecideFn — колбэк предела, который поставил UI; nil = фоновый вход.
func (ac *AppController) CoreRejectDecideFn() func(int) bool {
	d := ac.coreRejectDecider()
	if d == nil {
		return nil
	}
	return func(n int) bool { return d(n) }
}

// CoreRejectProgressFn — колбэк хода, который поставил UI; nil = никто не смотрит.
func (ac *AppController) CoreRejectProgressFn() func(int) {
	p := ac.coreRejectProgress()
	if p == nil {
		return nil
	}
	return func(n int) { p(n) }
}

// DisableNodeNamedByCore выключает в СОХРАНЁННОМ состоянии узел, который
// назвала ошибка реального старта демона. false = тег не сопоставлен,
// ошибка не про узел, или записать не удалось — вызывающий ведёт себя как
// раньше (лог, сообщение).
//
// sent — конфиг, который получил демон: он может отличаться от config.json
// порядком узлов (форма под ядро службы), а ошибка называет узел номером.
func (ac *AppController) DisableNodeNamedByCore(errText string, sent []byte) bool {
	if ac == nil || ac.FileService == nil {
		return false
	}
	return ac.disableNodeNamedByCoreAt(errText, sent, platform.GetWizardStatePath(ac.FileService.Layout.Data))
}

func (ac *AppController) disableNodeNamedByCoreAt(errText string, sentConfig []byte, statePath string) bool {
	if ac == nil || ac.FileService == nil || strings.TrimSpace(errText) == "" || statePath == "" {
		return false
	}
	errText = stripANSI(errText)
	s, err := state.Load(statePath)
	if err != nil {
		debuglog.WarnLog("corereject: load state for start reject: %v", err)
		return false
	}
	td, _, terr := ac.loadTemplateForBuild(ac.FileService.Layout)
	if terr != nil {
		debuglog.WarnLog("corereject: template for start reject: %v", terr)
		td = nil
	}
	nodes, parserRes, snapErr := buildSnapshotFromState(s, ac.FileService.Layout, nil, td)
	if snapErr != nil {
		debuglog.WarnLog("corereject: snapshot for start reject: %v", snapErr)
		return false
	}
	links := stateNodeLinks(parserRes)
	if td != nil && mixin.AnyEnabled(s.Mixins) {
		res, buildErr := build.Build(stateBuildInputs(s, nodes, td, ac.FileService.Layout.Data))
		if buildErr != nil {
			// Не известно, какие узлы изменил миксин, — не выключается ни один.
			debuglog.WarnLog("corereject: build for start reject: %v", buildErr)
			return false
		}
		links = build.WithoutMixinChanged(links, res.MixinChangedTags)
	}
	tags := make(map[string]bool, len(links))
	for tag := range links {
		tags[tag] = true
	}
	// Отправленного на руках нет (лаунчер перезапущен) — судим по config.json.
	var sent corereject.SentConfig
	if len(sentConfig) == 0 {
		if data, rerr := os.ReadFile(ac.FileService.ConfigPath); rerr == nil {
			sentConfig = data
		}
	}
	if len(sentConfig) > 0 {
		sent = corereject.SentConfigFromJSON(sentConfig)
	}
	rej, ok := corereject.ParseSent(errText, corereject.TagsOf(tags), sent)
	if !ok {
		return false
	}
	rej = blameChain(func(cfg []byte) error {
		return checkConfigBytes(coreRejectCheck, ac.FileService.SingboxPath, ac.FileService.ConfigPath, cfg)
	}, sentConfig, rej, corereject.TagsOf(tags), false)
	link, has := links[rej.Tag]
	if !has || link.Tag == "" {
		return false
	}
	d := &savedStateDisabler{s: s, path: statePath}
	if !d.Disable(link, strings.TrimSpace(rej.Text)) {
		return false
	}
	if err := d.Commit(); err != nil {
		debuglog.ErrorLog("corereject: start-reject disable not saved: %v", err)
		return false
	}
	debuglog.WarnLog("corereject: start named %q — turned off (%s)", rej.Tag, rej.Text)
	return true
}
