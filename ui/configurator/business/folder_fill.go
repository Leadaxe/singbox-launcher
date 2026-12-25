// File folder_fill.go — наполнение папки узлами из текста (SPEC 116 этап 3,
// W6; требование цели 2, сценарий С1).
//
// Второй адрес назначения для ТОГО ЖЕ разбора, что кормит корневой Add:
// `parseSourceInput` (source_input.go) даёт узлы, а здесь они кладутся в
// `Source.Nodes` папки вместо `model.Sources`. Своего разбора тут нет и быть
// не может — см. шапку source_input.go.
//
// # Чем это отличается от корневой ветки
//
//   - подписка узлом не становится: контейнер внутрь контейнера не кладут
//     (вложенных папок нет — features/sources.md). Подписочная строка во
//     входе папки — не молчаливый пропуск, а названная ошибка;
//   - уникализация тега считается в пределах ЭТОЙ папки, а не корня: сырой
//     тег — идентичность узла внутри контейнера (SPEC 112), и два одинаковых
//     там невозможны. У корня дедуп другой — по исходному URI;
//   - `Source.ID` узлам не выдаётся: ULID есть только у Source, а узел папки
//     адресуется парой (FolderID, сырой тег).
//
// Побочки, ВИДИМЫЕ пользователю (BumpRevision / MarkAsChanged / диалоги), —
// на вызывающем UI, как у node_move.go: одна пользовательская операция
// (мультивыбор файлов) зовёт эту функцию по разу на файл, а ревизия обязана
// дёрнуться один раз.
//
// Инвалидация кэшей — наоборот, ЗДЕСЬ: пул узлов и счётчики строк выведены из
// состава, и оставлять их снятие вызывающему значило раз за разом получать
// «0 nodes» у наполненной папки (ловушка cache-invalidation-pairs). Вызов
// идемпотентен, лишний раз из UI ничего не стоит.
package business

import (
	"errors"
	"fmt"
	"strings"

	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// AppendNodesToFolder разбирает `input` и кладёт полученные узлы в хвост
// `Source.Nodes` папки `folderID`.
//
// `defaultTag` — имя для узлов, у которых своего имени во входе не было (нет
// `#fragment` у ссылки, нет `tag` у JSON-объекта). Правило
// features/sources.md §«Наполнение папки» п.1: при импорте файлов таким
// именем становится имя файла. Пусто — остаётся заглушка `server-N`.
// Несколько безымянных узлов из одного входа получают `defaultTag`, `-2`,
// `-3`… той же уникализацией, что и остальные: имя файла одно, а узлов в нём
// может быть много.
//
// В хвост, а не сортировкой: порядок узлов папки принадлежит пользователю
// (features/sources.md §«Наполнение папки»), и приехавший узел не вправе
// раздвигать чужие позиции — ровно как у placeNodeIntoFolder.
//
// Возвращает результат: сколько узлов легло и сколько подписочных строк
// пришлось отбросить. Отброшенные СЧИТАЮТСЯ, а не молчат: смешанный вход
// (пара ссылок и подписка одним куском) — законная вставка, ронять её целиком
// незачем, но и терять строку молча нельзя. Когда узлов не получилось вовсе,
// а подписка была, это уже не предупреждение, а ошибка операции —
// `ErrSubscriptionInFolder`.
func AppendNodesToFolder(m *wizardmodels.WizardModel, folderID, input string, defaultTag string) (FolderFillResult, error) {
	var res FolderFillResult
	if m == nil {
		return res, fmt.Errorf("add nodes: model is nil")
	}
	idx, err := lookupFolderIndex(m, folderID)
	if err != nil {
		return res, err
	}
	folder := &m.Sources[idx]

	parsed, err := parseSourceInput(bareProxiesAsLinks(strings.TrimSpace(input)), len(folder.Nodes))
	if err != nil {
		return res, err
	}
	// Контейнеры из вставленной записи хранения (source_record_paste.go):
	// вложенных папок нет, поэтому папка-запись высыпается в эту папку своими
	// узлами (внутренние ссылки переезжают на ULID адресата), а подписка-запись
	// — тот же отказ, что и подписочная строка.
	subscriptions := len(parsed.Subscriptions)
	for i := range parsed.Containers {
		c := parsed.Containers[i]
		switch c.Kind {
		case corestate.SourceKindFolder:
			flat := flattenRecordNodesInto(c, folderID)
			parsed.Nodes = append(parsed.Nodes, flat...)
			for range flat {
				parsed.URIOf = append(parsed.URIOf, "")
				parsed.Unnamed = append(parsed.Unnamed, false)
			}
		case corestate.SourceKindSubscription:
			subscriptions++
		}
	}

	// Подписка в папку не кладётся ни узлом, ни вложенным контейнером.
	// Сказать об этом обязательно: пользователь вставил строку и вправе знать,
	// почему она не превратилась ни во что.
	if len(parsed.Nodes) == 0 && subscriptions > 0 {
		return res, ErrSubscriptionInFolder
	}
	res.SkippedSubscriptions = subscriptions

	names := autoNamesForServer(m, idx, -1)
	before := modelCopyForEdit(m)

	placedAt := make([]int, len(parsed.Nodes))
	for i := range parsed.Nodes {
		placedAt[i] = -1
		node := parsed.Nodes[i]
		// Имя из внешнего источника (имя файла) — только безымянному узлу:
		// собственный `#fragment` пользователь написал сам, и подменять его
		// именем файла значило бы терять его выбор.
		if defaultTag != "" && i < len(parsed.Unnamed) && parsed.Unnamed[i] {
			node.Tag = defaultTag
		}
		node.Tag = names.forNode(&node).Free(node.Tag)
		if node.Tag == "" {
			continue
		}
		reseedTailscaleStateDir(&node)
		folder.Nodes = append(folder.Nodes, node)
		placedAt[i] = len(folder.Nodes) - 1
		res.Added++
	}
	// SPEC 206: detour'ы соседей по вставке — по тегам, под которыми они
	// легли в папку, и с id этой папки.
	placed := make([]*corestate.Node, len(placedAt))
	for i, at := range placedAt {
		if at >= 0 {
			placed[i] = &folder.Nodes[at]
		}
	}
	pastedDetours(parsed, placed, folder.ID)

	if res.Added == 0 && res.SkippedSubscriptions > 0 {
		return FolderFillResult{}, ErrSubscriptionInFolder
	}
	if res.Added > 0 {
		if refusal := relinkRefusal(before, m); refusal != "" {
			folder.Nodes = before.Sources[idx].Nodes
			return FolderFillResult{}, errors.New(refusal)
		}
		InvalidateNodePool(m)
	}
	return res, nil
}

// FolderFillResult — исход одного наполнения папки.
type FolderFillResult struct {
	// Added — сколько узлов легло в папку.
	Added int
	// SkippedSubscriptions — сколько подписочных строк во входе пришлось
	// отбросить: вложенных контейнеров нет, и подписка узлом не становится.
	SkippedSubscriptions int
}

// ErrSubscriptionInFolder — во входе была подписка, а узлов не получилось.
//
// Сентинел, а не форматная строка: UI обязан ПОДМЕНИТЬ этот случай своим
// переведённым текстом (business пользовательских строк не переводит), а
// сравнение по подстроке сообщения ломается от любой правки формулировки —
// молча, без единой ошибки компиляции.
var ErrSubscriptionInFolder = errors.New(
	"a subscription URL cannot be added to a folder — add it in Sources, then fill the folder from it")

// TagFromFileName — тег узла из имени импортируемого файла
// (features/sources.md §«Наполнение папки» п.1: «узлу без собственного имени
// во фрагменте тег даётся из имени файла»).
//
// Расширение отбрасывается: `Netherlands.conf` человек называет
// «Netherlands», и тег `Netherlands.conf` в списке outbound'ов выглядел бы
// как чужая внутренность. Разделители пути срезаются на всякий случай —
// нативные диалоги отдают полный путь, а тег с `/` внутри сломал бы фильтры
// Направлений.
func TagFromFileName(path string) string {
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		p = p[i+1:]
	}
	if i := strings.LastIndex(p, "."); i > 0 {
		p = p[:i]
	}
	return strings.TrimSpace(p)
}

// bareProxiesAsLinks переводит строки `http(s)://`, похожие на прокси, в схему
// прокси. Подписок в папке не бывает, поэтому спорить здесь не с чем; в корне
// такая строка остаётся сначала подпиской.
func bareProxiesAsLinks(input string) string {
	lines := strings.Split(input, "\n")
	for i, l := range lines {
		if link, ok := subscription.BareProxyLink(l); ok {
			lines[i] = link
		}
	}
	return strings.Join(lines, "\n")
}
