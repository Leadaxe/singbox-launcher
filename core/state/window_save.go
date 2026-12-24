package state

import (
	"errors"
	"fmt"
	"reflect"

	"singbox-launcher/internal/debuglog"
)

// Сохранение окна, открытого раньше, чем файл в последний раз изменился.
//
// Окно Конфигуратора пишет состояние целиком, а результат загрузки подписок и
// вердикты ядра пишут в файл мимо него. Отличить «пользователь поменял» от
// «поменялось на диске» можно только по третьей точке — записям, которые окно
// прочитало (SourcesBase).

// SourcesBase — источники, какими их прочитало окно.
type SourcesBase map[string]Source

// NewSourcesBase снимает копию источников.
func NewSourcesBase(sources []Source) SourcesBase {
	base := make(SourcesBase, len(sources))
	for i := range sources {
		if sources[i].ID != "" {
			base[sources[i].ID] = sources[i].Clone()
		}
	}
	return base
}

// SetCoreRejected отмечает в точке отсчёта вердикт ядра, который записали в
// файл и показали окну: снятый потом рукой, он не должен вернуться с диска.
func (b SourcesBase) SetCoreRejected(link NodeLink, body []byte, reason string) {
	for id, src := range b {
		one := []Source{src}
		if _, n := FindNodeByLink(one, link); n != nil && BodiesEquivalent(n.Body, body) {
			n.SetCoreRejected(reason)
			b[id] = one[0]
			return
		}
	}
}

// SaveOver записывает состояние окна s поверх файла path. Результаты загрузок
// и вердикты ядра, появившиеся в файле после чтения base, переносятся в s;
// остальное берётся из окна. base == nil — окно этот файл не читало, s пишется
// как есть. s.Sources получает новые записи: общие с моделью окна не правятся.
func SaveOver(path string, s *State, base SourcesBase) error {
	if s == nil {
		return fmt.Errorf("state: SaveOver called with nil state")
	}
	defer lockFile(path)()
	if base != nil {
		disk, _, err := load(path, true)
		if err == nil {
			s.Sources = mergeDiskIntoWindow(s.Sources, base, disk.Sources)
		} else if !errors.Is(err, ErrNotFound) {
			// Файл испорчен: переносить из него нечего, а правки окна целы.
			debuglog.WarnLog("state: %s is not readable, saved from the window as is: %v", path, err)
		}
	}
	return s.save(path)
}

// MergeSaved возвращает записанное в окно: sent — что окно отдало на запись,
// saved — что оказалось в файле, window — окно сейчас. Правило то же, что у
// SaveOver: поменянное в окне за время записи остаётся его. Результат с saved
// ничего не делит. false — запись ничего не принесла, window не изменился.
func MergeSaved(window, sent, saved []Source) ([]Source, bool) {
	if reflect.DeepEqual(sent, saved) {
		return window, false
	}
	own := make([]Source, len(saved))
	for i := range saved {
		own[i] = saved[i].Clone()
	}
	return mergeDiskIntoWindow(window, NewSourcesBase(sent), own), true
}

func mergeDiskIntoWindow(window []Source, base SourcesBase, disk []Source) []Source {
	diskByID := make(map[string]*Source, len(disk))
	for i := range disk {
		if disk[i].ID != "" {
			diskByID[disk[i].ID] = &disk[i]
		}
	}
	out := append([]Source(nil), window...)
	for i := range out {
		src := &out[i]
		d := diskByID[src.ID]
		b, known := base[src.ID]
		if d == nil || !known || d.Kind != src.Kind {
			continue
		}
		if src.Kind == SourceKindSubscription {
			mergeDiskSubscription(src, &b, d)
			continue
		}
		carryDiskVerdict(&src.Node, &b.Node, &d.Node)
		if len(src.Nodes) > 0 {
			src.Nodes = append([]Node(nil), src.Nodes...)
			carryDiskVerdicts(src.Nodes, b.Nodes, d.Nodes)
		}
	}
	return out
}

// mergeDiskSubscription — подписка: чей результат загрузки свежее, того и
// состав узлов, статус и заголовки. Правки пользователя в окне остаются.
func mergeDiskSubscription(win, base, disk *Source) {
	if win.URL != disk.URL {
		return // адрес сменили: на диске узлы другого адреса
	}
	win.PendingDisabled = mergePending(win.PendingDisabled, base.PendingDisabled, disk.PendingDisabled)
	if !diskFetchIsNewer(win, base, disk) {
		win.Nodes = append([]Node(nil), win.Nodes...)
		carryDiskVerdicts(win.Nodes, base.Nodes, disk.Nodes)
		return
	}
	winNodes, baseNodes := nodesByTag(win.Nodes), nodesByTag(base.Nodes)
	nodes := make([]Node, len(disk.Nodes))
	for i := range disk.Nodes {
		n := disk.Nodes[i].Clone()
		if edited := winNodes[n.Tag]; edited != nil {
			applyUserNodeEdits(&n, edited, baseNodes[n.Tag])
		}
		nodes[i] = n
	}
	win.Nodes = nodes
	win.UpdateStatus = disk.UpdateStatus
	win.Meta = disk.Meta
}

// diskFetchIsNewer — на диске загрузка, которой окно не видело, и сам
// пользователь после неё в окне подписку не обновлял. Время — RFC3339 UTC с
// точностью до секунды, поэтому «та же секунда» решает сравнение записей.
func diskFetchIsNewer(win, base, disk *Source) bool {
	if sameFetch(disk, base) || attemptAt(disk.UpdateStatus) < attemptAt(base.UpdateStatus) {
		return false
	}
	return sameFetch(win, base) || attemptAt(disk.UpdateStatus) > attemptAt(win.UpdateStatus)
}

// sameFetch — записи получены одной загрузкой: тот же статус и тот же состав.
func sameFetch(a, b *Source) bool {
	if len(a.Nodes) != len(b.Nodes) || !reflect.DeepEqual(a.UpdateStatus, b.UpdateStatus) {
		return false
	}
	for i := range a.Nodes {
		if a.Nodes[i].Tag != b.Nodes[i].Tag {
			return false
		}
	}
	return true
}

func attemptAt(st *SubUpdateStatus) string {
	if st == nil {
		return ""
	}
	return st.LastAttemptAt
}

// applyUserNodeEdits накладывает на узел с диска то, что в окне поменял
// пользователь: включённость и detour. base == nil — узел появился в окне
// обновлением: сравнивается с узлом без правок.
func applyUserNodeEdits(n, win, base *Node) {
	if base == nil {
		base = &Node{Enabled: true}
		if win.DisabledByRule || win.IsUnsupported() {
			base.Enabled = win.Enabled
		}
	}
	verdictCleared := base.CoreRejectedReason() != "" && win.CoreRejectedReason() == ""
	if !n.IsUnsupported() && (win.Enabled != base.Enabled || verdictCleared) {
		if reason := win.CoreRejectedReason(); reason != "" && !win.Enabled {
			// Выключила проверка вкладки Final; о другом теле вердикт молчит.
			if BodiesEquivalent(n.Body, win.Body) {
				n.SetCoreRejected(reason)
			}
		} else {
			n.SetNodeEnabled(win.Enabled)
		}
	}
	if n.Kind == SourceKindServer && !reflect.DeepEqual(win.Detour, base.Detour) {
		n.Detour = clonePtr(win.Detour)
	}
	if n.Kind == SourceKindServer && !reflect.DeepEqual(win.HandshakeDetour, base.HandshakeDetour) {
		n.HandshakeDetour = clonePtr(win.HandshakeDetour)
	}
}

// carryDiskVerdicts — вердикты ядра, записанные после чтения окном, для узлов
// контейнера с тем же составом. nodes — уже своя копия среза.
func carryDiskVerdicts(nodes, base, disk []Node) {
	baseByTag, diskByTag := nodesByTag(base), nodesByTag(disk)
	for i := range nodes {
		b, d := baseByTag[nodes[i].Tag], diskByTag[nodes[i].Tag]
		if b != nil && d != nil {
			carryDiskVerdict(&nodes[i], b, d)
		}
	}
}

// carryDiskVerdict переносит вердикт с диска, если узел в окне не меняли.
func carryDiskVerdict(n, base, disk *Node) {
	reason := disk.CoreRejectedReason()
	if reason == "" || reason == base.CoreRejectedReason() {
		return
	}
	if n.Enabled != base.Enabled || n.CoreRejectedReason() != base.CoreRejectedReason() ||
		!BodiesEquivalent(n.Body, base.Body) || !BodiesEquivalent(n.Body, disk.Body) {
		return
	}
	own := n.Clone()
	own.SetCoreRejected(reason)
	*n = own
}

// mergePending — отметки «выключить при первой загрузке»: добавленные на диске
// приходят, снятые там загрузкой уходят, правки окна остаются.
func mergePending(win, base, disk []string) []string {
	inBase, inDisk, inWin := stringSet(base), stringSet(disk), stringSet(win)
	var out []string
	for _, t := range win {
		if !inBase[t] || inDisk[t] {
			out = append(out, t)
		}
	}
	for _, t := range disk {
		if !inBase[t] && !inWin[t] {
			out = append(out, t)
		}
	}
	return out
}

func stringSet(list []string) map[string]bool {
	out := make(map[string]bool, len(list))
	for _, s := range list {
		out[s] = true
	}
	return out
}

func nodesByTag(nodes []Node) map[string]*Node {
	out := make(map[string]*Node, len(nodes))
	for i := range nodes {
		out[nodes[i].Tag] = &nodes[i]
	}
	return out
}
