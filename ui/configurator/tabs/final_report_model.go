// File final_report_model.go — логика вкладки «Итог» без единого виджета
// (SPEC 115 §1, §3).
//
// Отделено от вёрстки намеренно: гейт кнопки Save и состав отчёта — это то,
// что обязано быть проверено тестами, а тесты на вёрстку и формулировки в
// проекте запрещены. Всё, что здесь лежит, — чистые функции от состояния
// сборки; ни одна не трогает fyne.
package tabs

import (
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	finalTabHintText  = "Entering this tab runs a full build in memory: sources are parsed, references and chains are resolved, the outbound graph is checked. Nothing is written and the core is not restarted — the build only produces the report below. Save writes the state and rebuilds the working config.json."
	finalCleanText    = "The build passed with no warnings."
	finalBuildingText = "Building the config in memory…"
	// Разбор подписок не дал ни одного узла. Это ОШИБКА сборки, а не чистый
	// отчёт: конфиг без прокси-нод собирается и проходит валидацию, поэтому
	// молчание тут открыло бы Save на пустышке.
	finalNoNodesText = "The sources produced no nodes, so the build would contain no proxies. Check the Sources tab."
)

// finalBuildState — состояние вкладки «Итог» между заходами.
//
// Три исхода, а не два: «сборки ещё не было / идёт» ≠ «собралось» ≠
// «упало». У каждого своя поверхность (прелоадер, отчёт, текст ошибки) и своя
// судьба у кнопки Save.
type finalBuildState struct {
	// running — сборка идёт прямо сейчас.
	running bool
	// done — сборка дошла до конца и отчёт показан.
	done bool
	// err — сборка упала; отчёта нет, показывается текст ошибки.
	err error
	// gen — номер попытки, чей отчёт показан на экране.
	//
	// Реестр один на процесс, и писателей у него несколько: пока пользователь
	// читает отчёт, фоновое авто-обновление подписок вправе открыть свою
	// попытку. Признака «отчёт готов» тогда мало — он относился бы уже к чужой
	// сборке, и Save осталась бы открытой на итоге, которого никто не видел.
	gen config.BuildGeneration
}

// saveButtonVisible — гейт кнопки Save (SPEC 115 §1).
//
// Чистая функция состояния: Save открывается ТОЛЬКО после того, как сборка
// прошла и отчёт показан. Смысл гейта — не «защитить от ошибки», а порядок
// чтения: сохранение пересобирает боевой config.json, и человек обязан
// сначала увидеть, что именно соберётся, а уже потом решать.
//
// reportReadyFor — предикат «в реестре готов отчёт ИМЕННО этой попытки»
// (config.BuildReportReadyFor). Правка модели сбрасывает попытку, чужой
// писатель её перехватывает — в обоих случаях открытая Save обязана закрыться
// обратно. Без второго условия кнопка пережила бы собственное основание.
func saveButtonVisible(st finalBuildState, reportReadyFor func(config.BuildGeneration) bool) bool {
	if st.running || st.err != nil || !st.done {
		return false
	}
	if reportReadyFor == nil {
		return false
	}
	return reportReadyFor(st.gen)
}

// finalReportLine — строка отчёта; тексты общие с окном после Save машины.
type finalReportLine = wizardbusiness.BuildReportLine

func finalReportLines(entries []config.BuildReportEntry) []finalReportLine {
	return wizardbusiness.BuildReportLines(entries)
}

// finalReportDetail — карточка подробностей строки отчёта в терминах
// nodewarn.Text: у записи с кодом реестра — заголовок, объяснение, причина и
// решения по коду; у записи без кода — одна строка отчёта как тело.
//
// Та же функция описания, что у уведомлений узла: один код — одна карточка,
// где бы он ни встретился.
func finalReportDetail(l finalReportLine) nodewarn.Text {
	if code := strings.TrimSpace(l.Entry.Code); code != "" {
		texts := nodewarn.Describe([]state.NodeWarning{{Code: code, Params: l.Entry.Params}})
		if len(texts) == 1 && texts[0].Title != code {
			t := texts[0]
			// Реестр говорит о классе события, строка отчёта — о конкретном
			// адресате (источник, число узлов): без неё карточка «{count}
			// узлов не вошли» не сказала бы, чьи это узлы.
			if t.Body != l.Text {
				t.Body = l.Text + "\n\n" + t.Body
			}
			return t
		}
	}
	return nodewarn.Text{Title: locale.T("Details"), Body: l.Text, Severity: nodewarn.SeverityWarning}
}

// finalBuildStatusText — явный статус сборки над списком (SPEC 116 W12,
// фикс 4).
//
// До этой волны исход читался косвенно: пустой список означал «собралось
// чисто», непустой — «собралось с предупреждениями», а провал показывался
// одной красной строкой ВНУТРИ того же списка. Три разных исхода, отличимых
// только по содержимому, — и пользователь, пробежав список глазами, не знал
// главного: конфиг вообще собрался или нет.
//
// Чистая функция: вёрстка берёт у неё текст и важность.
func finalBuildStatusText(err error, warnings int) (string, bool) {
	if err != nil {
		return locale.Tf("Build FAILED: %v", err), true
	}
	if warnings == 0 {
		return locale.T("Build OK"), false
	}
	return locale.Tf("Build OK, %d warning(s)", warnings), false
}

// finalReportText — весь отчёт одним текстом для кнопки «Копировать».
//
// Обязан совпадать с тем, что видно на экране: копия, отличающаяся от
// показанного, бесполезна ровно там, где нужна больше всего — в переписке с
// поддержкой.
func finalReportText(lines []finalReportLine) string {
	if len(lines) == 0 {
		return locale.T(finalCleanText)
	}
	var sb strings.Builder
	sb.WriteString(locale.T("Build warnings:"))
	for _, l := range lines {
		sb.WriteString("\n• ")
		sb.WriteString(l.Text)
	}
	return sb.String()
}

// sourceIndexByID — позиция источника в модели по его ULID; -1, если такого
// нет.
//
// Логическая половина перехода «показать источник» (SPEC 115 §3): вкладка
// Sources умеет прокручиваться к строке по индексу, а запись отчёта знает
// только ULID. Разъехаться эти два представления могут легко — источник могли
// удалить между сборкой и кликом, — поэтому промах здесь законный исход, а не
// ошибка.
func sourceIndexByID(ids []string, sourceID string) int {
	if strings.TrimSpace(sourceID) == "" {
		return -1
	}
	for i, id := range ids {
		if id == sourceID {
			return i
		}
	}
	return -1
}
