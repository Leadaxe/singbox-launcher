// File node_warnings_migration.go — разовый пересчёт кодов деградации на
// узлах, сохранённых до конвейера (SPEC 131 W2c §3.5, ловушка Л3).
//
// # Зачем
//
// Коды узла (`Node.Warnings`) — производные данные: они отвечают на вопрос
// «что у этого тела сняли правила реестра» и считаются заново из origin.raw
// любым повторным разбором. У узлов, лежащих в state со времён до SPEC 131,
// их нет вовсе — а значит, нет и ⚠ в списке: человек видит узел, у которого
// молча срезали обфускацию, и повода заподозрить это у него нет.
//
// # Почему по телу, а не по origin.raw
//
// Пересбор из origin.raw — это ПЕРЕразбор: он даёт другое тело (правила
// парсера с тех пор менялись), то есть меняет узел, а не объясняет его.
// Здесь задача обратная — объяснить то тело, которое у узла УЖЕ есть.
// Поэтому санитайзер запускается по ТЕЛУ, а origin.raw не читается вовсе.
//
// Из origin берётся ровно одно — `kind`, то есть ВХОД узла. Он не участвует
// в разборе, он часть условия у правил, которые различают, кто сочинил
// значение: тело в форме ядра человек или подписка написали сами, и лаунчер
// его не переписывает, а предупреждает (потолок MTU у AmneziaWG, решение
// владельца 18.09.2026). Без этого исключение жило бы до первой же загрузки
// state — пересчёт увидел бы «вход неизвестен» и заклампил бы тело задним
// числом, то есть настройка пользователя исчезала бы от перезапуска.
//
// # Когда переписывается тело
//
// Только если санитайзер что-то снял или привёл (решение ТЗ §3.5, Л3).
// Тело, прошедшее правила чисто, остаётся байт в байт: иначе апгрейд
// переписал бы `state.json` целиком, и у всех узлов разом «изменилось тело»
// — ровно тот массовый шум, которого избегает вся кампания. Каждая
// перезапись — строка WARN в лог с тегом и кодами.
package state

import (
	"strings"

	"singbox-launcher/internal/debuglog"
)

// recountNodeWarnings проходит узлы состояния и досчитывает коды там, где их
// не считали ни разу (`Warnings == nil` при непустом `Body`).
//
// Возвращает число узлов, у которых ПЕРЕПИСАНО ТЕЛО, — именно оно решает,
// надо ли сохранять файл. Узел, у которого появились только коды, файла не
// требует: коды производные, и следующая загрузка посчитает их заново.
func recountNodeWarnings(s *State) int {
	if s == nil || migrationHooks.SanitizeBody == nil {
		return 0
	}
	rewritten := 0
	for i := range s.Sources {
		rewritten += recountOneNode(&s.Sources[i].Node, s.Sources[i].Node.Authored())
		if fromSubscription(s.Sources[i].Kind, &s.Sources[i].Node) && DropOwnOnlyFields(&s.Sources[i].Node) {
			rewritten++
		}
		// Член папки может быть авторским, узел подписки — никогда
		// (контракт 1.1.87, PARSING_PRINCIPLES §10.1).
		inFolder := s.Sources[i].Kind == SourceKindFolder
		for j := range s.Sources[i].Nodes {
			n := &s.Sources[i].Nodes[j]
			rewritten += recountOneNode(n, inFolder && n.Authored())
			if fromSubscription(s.Sources[i].Kind, n) && DropOwnOnlyFields(n) {
				rewritten++
			}
		}
	}
	return rewritten
}

func recountOneNode(node *Node, authored bool) int {
	if node == nil || node.Kind != SourceKindServer {
		return 0
	}
	// nil = «не считали», пустой список = «считали, чисто». Узел, у которого
	// коды уже есть, не трогаем: их поставил разбор, и он знает о входе
	// больше, чем мы знаем о теле.
	//
	// SPEC 132: считаются только ПРОИЗВОДНЫЕ коды. Узел, у которого в списке
	// лежит один вердикт ядра (`core_rejected`), по-прежнему «не считали»:
	// иначе выключенный страховкой узел навсегда остался бы без кодов своего
	// тела — а они и объясняют, за что ядро его не приняло.
	if len(node.Body) == 0 {
		return 0
	}
	// Правило, о котором у авторского тела только предупредили, с новой версией
	// реестра бывает жёстким: ядро отвергло бы весь конфиг (отпечаток у naive,
	// контракт 1.1.309). Такой узел пересчитывается, но меняется, только если
	// правка коснулась тела.
	counted := hasDerivedWarnings(node.Warnings)
	if counted && !(authored && hasNotApplied(node.Warnings)) {
		return 0
	}
	originKind := ""
	if node.Origin != nil {
		originKind = node.Origin.Kind
	}
	res, err := migrationHooks.SanitizeBody(SanitizeBodyRequest{Body: node.Body, OriginKind: originKind, Authored: authored})
	if err != nil || res == nil {
		if err != nil {
			debuglog.WarnLog("state: node %q: warnings not recounted: %v", node.Tag, err)
		}
		return 0
	}
	if counted && len(res.Body) == 0 {
		return 0
	}
	// Пустой срез, а не nil: узел «посчитан и чист». Различие живёт в
	// памяти — omitempty сотрёт его из файла, и следующая загрузка посчитает
	// заново по тому же телу с тем же результатом (цена ошибки нулевая,
	// см. комментарий у Node.Warnings).
	if res.Warnings == nil {
		res.Warnings = []NodeWarning{}
	}
	// Через ReplaceDerivedWarnings, а не присваиванием: пересчёт по телу не
	// вправе стереть вердикт ядра (SPEC 132, core/state/node_enabled.go).
	// Досчёт идёт только при Warnings==nil, то есть авторитетных записей у
	// узла и быть не может, — но правило одно на все шесть мест пересчёта, и
	// исключений у него нет.
	node.ReplaceDerivedWarnings(res.Warnings)

	if len(res.Body) == 0 {
		return 0 // санитайзер ничего не снял — тело остаётся байт в байт
	}
	node.Body = res.Body
	debuglog.WarnLog("state: node %q: body rewritten by the registry sanitizer (%s)",
		node.Tag, warningCodesLabel(res.Warnings))
	return 1
}

// hasNotApplied — есть ли предупреждение о правке, которой тело не получило.
func hasNotApplied(warns []NodeWarning) bool {
	for _, w := range warns {
		if w.Applied != nil && !*w.Applied {
			return true
		}
	}
	return false
}

// warningCodesLabel — коды строкой для WARN-записи.
func warningCodesLabel(warns []NodeWarning) string {
	if len(warns) == 0 {
		return "no codes"
	}
	parts := make([]string, 0, len(warns))
	for _, w := range warns {
		if w.Path != "" {
			parts = append(parts, w.Code+" @ "+w.Path)
			continue
		}
		parts = append(parts, w.Code)
	}
	return strings.Join(parts, ", ")
}
