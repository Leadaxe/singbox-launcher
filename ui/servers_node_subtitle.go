package ui

import (
	"fmt"
	"image/color"
	"net"
	"strings"
	"time"

	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// SPEC 095 — подзаголовок узла в списке серверов.
//
// Формат перенесён из LxBox (widgets/node_row.dart): под тегом идёт
// «протокол·транспорт·security» — `vless·ws·Reality`, `wireguard·awg2+`, —
// а у групп вместо протокола метка режима с размером пула и значками членов:
// `🔀 [15] 🇩🇪🇳🇱🇫🇮`.
//
// Данные берутся из сгенерированного config.json: Clash API их не отдаёт.

// groupNowSeparator — разделитель перед выбранным узлом группы.
//
// «‣» (U+2023) есть во ВСЕХ текстовых шрифтах темы (Inter + NotoSans
// Regular/Bold/Italic), поэтому рисуется без переключения шрифта и наследует
// серый цвет подзаголовка.
//
// НЕ «→» (U+2192): проверка глифов показала, что стрелка живёт ТОЛЬКО в
// InterSymbols — шрифте без букв и цифр. Ради одного символа Fyne переключает
// шрифт и возвращается обратно, роняя на шве .notdef: на экране выходило
// «→<тофу>». Тем же кончилось в dns_unified_rules.go.
//
// НЕ символы из emoji-шрифта (▶ U+25B6, ➡ U+27A1): это готовые ЦВЕТНЫЕ
// иконки, покрасить их в серый нельзя, и синий треугольник спорил с кнопкой
// ▶️ справа, читаясь как элемент управления.
const groupNowSeparator = "‣"

// maxPoolBadges — сколько значков членов показывать у группы.
//
// Пул провайдера бывает на 15+ узлов; вывести все значит растянуть строку и
// утопить в ней метку режима. Три-четыре флага дают понять состав, остальное
// видно в «Info».
const maxPoolBadges = 4

// serversNameTextSize — размер шрифта имени узла.
//
// Чуть меньше дефолтного размера темы: имя и подзаголовок должны уместиться
// в прежнюю высоту строки, с которой список был плотным.
const serversNameTextSize = 13

// serversNameMaxRunes — предел длины имени узла.
//
// canvas.Text не обрезает себя сам, а длинное имя вытолкнуло бы кнопки.
const serversNameMaxRunes = 34

// serversSubtitleTextSize — размер шрифта подзаголовка.
//
// Заметно мельче имени: подзаголовок поясняет строку, а не спорит с ней за
// внимание.
const serversSubtitleTextSize = 10

// serversTitleSubtitleGap — зазор между именем узла и подзаголовком.
//
// Оба текста — canvas.Text без собственных отступов, поэтому зазор нужен
// минимальный: строки иначе слипаются. Один пункт разделяет их ровно
// настолько, чтобы читались как заголовок с пояснением.
const serversTitleSubtitleGap = 1

// serversSubtitleMaxRunes — предел длины подзаголовка.
//
// canvas.Text не умеет обрезать себя многоточием, а длинная строка раздвигает
// строку списка и выталкивает кнопки за край. Обрезаем по рунам, а не байтам:
// в подзаголовке живут эмодзи-флаги.
const serversSubtitleMaxRunes = 42

// serversDelayTextSize — размер шрифта замера.
//
// Чуть крупнее подзаголовка: число — то, ради чего в список смотрят чаще
// всего, и оно должно читаться с первого взгляда.
const serversDelayTextSize = 12

// serversDelayColumnWidth — ширина зоны замера.
//
// Фиксированная, иначе кнопка ▶ прыгает по горизонтали от строки к строке:
// «31 ms» и «1194 ms» дают разную ширину, и список выглядит дёргано.
const serversDelayColumnWidth = 62

// serversDelayCellHeight — высота зоны замера.
//
// Совпадает с высотой соседней кнопки: иначе подложка выглядит приплюснутой
// рядом с ней.
const serversDelayCellHeight = 30

// canvasTextSetter адаптирует canvas.Text под интерфейс SetText, которого
// ждёт pingProxy.
//
// Замер показывается цветным текстом, а не кнопкой: widget.Button не даёт
// покрасить свой текст — Fyne предлагает только Importance, а тот заливает
// весь фон, и число тонет в заливке.
type canvasTextSetter struct {
	text *canvas.Text
}

// SetDelay показывает удачный замер: текст и цвет строятся из ЧИСЛА.
//
// Отдельный вход, потому что по тексту качество связи не восстановить:
// подпись локализована («%d ms» → «123 мс»), и любой разбор строки ломается
// на первом же переводе. Раньше так и было — русский «123 мс» не подходил под
// суффикс «ms» и красился как ошибка, то есть здоровый узел горел красным.
func (s *canvasTextSetter) SetDelay(delay int64) {
	if s == nil || s.text == nil {
		return
	}
	s.text.Text = serversDelayText(delay)
	s.text.Color = serversDelayColor(delay)
	s.text.Refresh()
}

// SetText обновляет текст и перерисовывает его.
//
// Цвет ставится ПО СОДЕРЖИМОМУ, иначе прежний остаётся на новом тексте: «…»
// после ошибки было красным (нажатие выглядело как промах). Различаются
// ровно два известных состояния — ожидание и ошибка; всё прочее (в том числе
// «Ping»/«Пинг» — приглашение к замеру) нейтрально и НИКОГДА не красное.
// Числовой замер сюда не приходит: для него есть SetDelay.
func (s *canvasTextSetter) SetText(v string) {
	if s == nil || s.text == nil {
		return
	}
	s.text.Text = v
	switch v {
	case serversDelayPendingText:
		s.text.Color = theme.Color(theme.ColorNamePlaceHolder)
	case locale.T("Error"):
		s.text.Color = serversDelayColor(-1)
	default:
		s.text.Color = theme.Color(theme.ColorNamePlaceHolder)
	}
	s.text.Refresh()
}

// serversCoreDelayPrefix — пометка задержки, которую намерило ядро (авто-группа
// по своему тестовому адресу), а не лаунчер по цели из настроек. Тот же знак,
// что в LxBox; цифра при этом приглушена.
const serversCoreDelayPrefix = "~"

// serversDelayPendingText — что стоит в ячейке, пока идёт замер. Отдельная
// константа, потому что по ней же canvasTextSetter узнаёт состояние ожидания
// и красит его нейтрально.
const serversDelayPendingText = "…"

// serversDelayMinPending — сколько «…» держится на экране минимум.
//
// Мгновенный отказ (узла нет в конфиге, транспорт недоступен) возвращается за
// единицы миллисекунд, и без нижней границы индикация не успевала
// отрисоваться: человек видел прежнее значение и не понимал, приняли ли его
// нажатие. 180 мс — заметно глазу и не воспринимается как задержка.
const serversDelayMinPending = 180 * time.Millisecond

// serversDelayText форматирует замер для колонки.
//
// Когда замера ещё не было — «Ping»: зона кликабельна, и пустая ячейка этого
// не сообщает, пользователь просто не знает, что по ней можно нажать.
func serversDelayText(delay int64) string {
	switch {
	case delay > 0:
		return locale.Tf("%d ms", delay)
	case delay == -1:
		return locale.T("Error")
	default:
		return locale.T("Ping")
	}
}

// serversDelayColor красит замер по качеству связи.
//
// Цвет несёт СЛОВО, а не фон: заливка кнопки через Importance топит текст и
// заставляет строку кричать. Шкала как на мобиле — зелёный до 150 мс,
// жёлтый до 300, оранжевый выше, красный на ошибке.
func serversDelayColor(delay int64) color.Color {
	switch {
	case delay == -1:
		return color.NRGBA{R: 235, G: 90, B: 90, A: 255}
	case delay <= 0:
		return theme.Color(theme.ColorNamePlaceHolder)
	case delay < 150:
		return color.NRGBA{R: 80, G: 200, B: 110, A: 255}
	case delay < 300:
		return color.NRGBA{R: 220, G: 190, B: 80, A: 255}
	default:
		return color.NRGBA{R: 235, G: 150, B: 70, A: 255}
	}
}

// truncateRunes обрезает строку по рунам, добавляя многоточие.
//
// По рунам, а не байтам: в тегах живут эмодзи-флаги, и обрезка по байтам
// разрубила бы их посередине.
func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

// truncateSubtitle обрезает подзаголовок до serversSubtitleMaxRunes.
func truncateSubtitle(s string) string {
	runes := []rune(s)
	if len(runes) <= serversSubtitleMaxRunes {
		return s
	}
	return string(runes[:serversSubtitleMaxRunes-1]) + "…"
}

// serversNodeSubtitle строит подзаголовок для строки списка.
//
// Пустая строка означает «показывать нечего» — узла нет в конфиге либо это
// служебный outbound. Вызывающий в этом случае прячет Label.
//
// Конфиг берётся по scope (effectiveNodeConfigPath): вкладка Remote описывает
// ядро удалённой машины, и узлы, существующие только там (её endpoint'ы,
// её локальные источники), в локальном bin/config.json не найдутся — подпись
// молча пропадала.
func serversNodeSubtitle(ac *core.AppController, proxyInfo api.ProxyInfo, scope services.ProxyScope) string {
	if ac == nil || ac.FileService == nil {
		return ""
	}
	nodes := wizardbusiness.LoadConfigNodes(effectiveNodeConfigPath(ac, scope))
	node := nodes.Lookup(proxyInfo.Name)
	if node == nil || node.IsService() {
		return ""
	}

	if node.IsGroup() {
		return groupSubtitle(node, proxyInfo.NowOrEmpty())
	}
	// SPEC 131 §6: узел, у которого конвейер что-то снял или привёл, говорит
	// об этом ПЕРВЫМ делом. Состав («vless·ws·tls») читается и из окна Info,
	// а снятое поле не видно больше нигде и молча меняет поведение узла.
	//
	// Глиф тот же ⚠, что у остальных пометок списка: новых знаков волна не
	// заводит, а развилка «какой именно смысл» живёт в окне узла.
	if warn := nodewarn.Subtitle(nodeWarningsFor(ac, proxyInfo.Name, scope)); warn != "" {
		return warn
	}
	base := strings.Join(node.SubtitleParts(), "·")
	if strings.EqualFold(node.Type, configtypes.SchemeTailscale) {
		return tailscaleSubtitle(ac, node, proxyInfo.Name, scope, base)
	}
	return base
}

// tailscaleSubtitle — подзаголовок узла Tailscale: роль узла в tailnet
// (SPEC 157). У обычного узла подзаголовок описывает транспорт, а у
// Tailscale транспорт один и тот же, и единственное, что отличает узлы
// друг от друга в списке, — через чей выход идёт трафик:
//
//	tailscale ‣ gl-mt2500 · direct 31.184.97.44:41641 — выход через машину
//	                        tailnet и путь до неё (SPEC 158);
//	tailscale·exit node     — сам узел анонсируется выходом;
//	tailscale               — выхода нет (трафик только в tailnet).
//
// Выход берётся с живого статуса ядра — он говорит, через кого трафик идёт
// СЕЙЧАС; без статуса (ядро не запущено, снимка нет) — из `exit_node`
// собранного конфига, то есть то, что будет после запуска. Разделитель тот
// же, что у группы перед выбранным узлом: смысл тот же — «идёт через».
// Путь (direct / peer relay / relay <регион>) — из того же снимка потока,
// только у живого выхода; пока ядро выходу не писало, пути нет и хвоста нет.
func tailscaleSubtitle(ac *core.AppController, node *wizardbusiness.ConfigNode, tag string, scope services.ProxyScope, base string) string {
	if adv, _ := node.Raw["advertise_exit_node"].(bool); adv {
		return base + "·" + locale.T("exit node")
	}
	exit, path := "", ""
	if st, ok := ac.TailscaleStatus(core.TailscaleIn(scope), tag); ok && st.ExitNode != nil {
		exit = st.ExitNode.HostName
		if exit == "" && len(st.ExitNode.TailscaleIPs) > 0 {
			exit = st.ExitNode.TailscaleIPs[0]
		}
		path = tailscalePathText(*st.ExitNode)
	}
	if exit == "" {
		written, _ := node.Raw["exit_node"].(string)
		exit = tailscaleExitShortName(written)
	}
	if exit == "" {
		return base
	}
	if path != "" {
		exit += " · " + path
	}
	return base + " " + groupNowSeparator + " " + exit
}

// tailscaleExitShortName — имя выхода для подзаголовка: у MagicDNS-имени
// (`gl-mt2500.tail-net.ts.net`) — первая метка, она и есть имя машины;
// IP-адрес остаётся как есть. Полное имя не влезает в подзаголовок и
// обрезалось бы многоточием ровно там, где хвост одинаков у всех машин.
func tailscaleExitShortName(exit string) string {
	exit = strings.TrimSpace(exit)
	if exit == "" || net.ParseIP(exit) != nil {
		return exit
	}
	if i := strings.IndexByte(exit, '.'); i > 0 {
		return exit[:i]
	}
	return exit
}

// groupSubtitle описывает группу: режим, размер пула и текущий выбор.
//
// urltest ядро проверяет замерами и выбирает лучший — «🎯»; selector отдаёт
// выбор пользователю — «🔀». Иконки повторяют смысл, принятый в LxBox.
//
// now — тег узла, который группа держит активным (Clash API, поле "now").
// Он важнее набора флагов: состав пула виден в «Info» и меняется редко, а
// выбор меняется на каждом замере, и именно через него идёт трафик. Флаги
// членов показываются только когда выбор неизвестен — иначе строка была бы
// пустой там, где ядро ещё не отчиталось.
func groupSubtitle(node *wizardbusiness.ConfigNode, now string) string {
	icon, mode := groupModeLabel(node)

	label := fmt.Sprintf("%s [%d]", icon, len(node.GroupMembers))
	if mode != "" {
		label += " " + mode
	}

	if now = strings.TrimSpace(now); now != "" {
		return label + " " + groupNowSeparator + " " + now
	}

	if badges := poolBadges(node.GroupMembers); badges != "" {
		label += " " + badges
	}
	return label
}

// groupModeLabel подбирает значок и подпись режима отбора.
//
// Тип outbound'а («urltest») говорит лишь о том, что ядро само выбирает узел,
// но НЕ как именно: у urltest есть собственное поле `mode` (расширение форка,
// SPEC 088) — «round_robin» раздаёт трафик по пулу, «least_test» держит один
// самый быстрый. Раньше подзаголовок читал только тип, и смена режима на
// экране никак не отражалась.
func groupModeLabel(node *wizardbusiness.ConfigNode) (icon, mode string) {
	if node.Type != "urltest" {
		// selector — выбор делает пользователь, режима отбора нет. В списке
		// серверов такие группы обычно не показываются (селекторы уходят
		// наверх, в выбор группы), но ветка нужна: значок обязан отличаться
		// от round_robin, иначе типы стали бы неразличимы. Она отрабатывает
		// на вложенных селекторах — например, когда группа «vpn ②» держит
		// активным «proxy-out», который сам является selector'ом.
		//
		// «🖐» U+1F590 — подобрана в каталоге глифов (вкладка 🔤).
		return "\U0001F590", ""
	}

	raw, _ := node.Raw["mode"].(string)
	return urltestModeIconLabel(raw, node.Raw["tolerance"])
}

// urltestModeIconLabel — значок и подпись режима urltest по телу группы
// (SPEC 195: обе пары имён ядра, «держать» = fastest + tolerance:false).
// Общая для списка серверов и превью визарда.
func urltestModeIconLabel(raw string, tolerance interface{}) (icon, mode string) {
	switch configtypes.URLTestGroupModeKind(raw, tolerance) {
	case configtypes.GroupModeKindBalancer:
		// Балансировка по пулу: трафик расходится между узлами.
		//
		// «🚦» U+1F6A6 — светофор: трафик разводится по узлам (выбор
		// владельца 01.12.2026; прежде стояла «⭐» U+2B50).
		//
		// НЕ «🔀» U+1F500: мелкий рисунок из переплетённых стрелок на 10pt
		// схлопывался в неразличимое пятно. НЕ «⚡» U+26A1: не рисуется
		// вовсе — узкий глиф режет баг прямоугольника в go-text/render,
		// см. tailscalePathGlyphDirect в servers_node_info_tailscale.go.
		return "\U0001F6A6", locale.T("balancer")
	case configtypes.GroupModeKindHold:
		// Удержание: группа держится за выбранный узел до его отказа,
		// пробуется только он.
		//
		// «📌» U+1F4CC — кнопка-булавка: «приколот к узлу».
		return "\U0001F4CC", locale.T("hold")
	case configtypes.GroupModeKindOrdered:
		// priority failover (ядро lx.40): первый живой узел списка с
		// возвратом наверх, резерв последним. «🔻» U+1F53B — спуск по
		// списку; одноцветный треугольник читается на кегле подзаголовка.
		// НЕ «🔢» U+1F522: цифры в квадрате на 10pt сливались в пятно
		// (замена по слову владельца 01.12.2026).
		return "\U0001F53B", locale.T("failover")
	case configtypes.GroupModeKindFastest:
		// Умолчание urltest — один самый быстрый по замерам.
		return "\U0001F6A9", locale.T("fastest")
	default:
		// Незнакомый режим: показываем как есть, не выдумывая перевод.
		return "\U0001F6A9", raw
	}
}

// poolBadges собирает значки членов пула — по флагу с каждого тега.
//
// Флаг несёт больше смысла, чем усечённое имя: пользователь читает состав
// одним взглядом. Члены без флага пропускаются, а не заменяются заглушкой,
// иначе строка забивается мусором.
func poolBadges(members []string) string {
	var b strings.Builder
	seen := make(map[string]struct{}, maxPoolBadges)
	shown := 0

	for _, tag := range members {
		if shown >= maxPoolBadges {
			break
		}
		flag := leadingFlag(tag)
		if flag == "" {
			continue
		}
		if _, dup := seen[flag]; dup {
			// Пул часто состоит из серверов одной страны — повторять один
			// флаг четырежды бессмысленно.
			continue
		}
		seen[flag] = struct{}{}
		b.WriteString(flag)
		shown++
	}

	if shown > 0 && len(members) > shown {
		b.WriteString("…")
	}
	return b.String()
}

// leadingFlag достаёт из тега флаг страны — пару Regional Indicator.
//
// Ищет по всему тегу, а не только в начале: провайдеры ставят перед флагом
// префикс источника («AL:🇩🇪-Германия»).
func leadingFlag(tag string) string {
	runes := []rune(tag)
	for i := 0; i+1 < len(runes); i++ {
		if isRegionalIndicator(runes[i]) && isRegionalIndicator(runes[i+1]) {
			return string(runes[i : i+2])
		}
	}
	return ""
}

// isRegionalIndicator сообщает, входит ли руна в блок Regional Indicator
// Symbol (U+1F1E6…U+1F1FF) — из пар этих символов состоят флаги.
func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}
