package ui

import (
	"fmt"
	"net"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"singbox-launcher/api"
	"singbox-launcher/core"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/services"
	"singbox-launcher/internal/icons"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	wizardbusiness "singbox-launcher/ui/configurator/business"
)

// SPEC 095 — подробности узла в списке серверов.
//
// «протокол · транспорт · security», а у групп — режим, размер пула и выбор.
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

// serversDelayColumnWidth — ширина зоны замера.
//
// Фиксированная, иначе кнопка ▶ прыгает по горизонтали от строки к строке:
// «31 ms» и «1194 ms» дают разную ширину, и список выглядит дёргано.
const serversDelayColumnWidth = 62

// serversCoreDelayPrefix — пометка задержки, которую намерило ядро (авто-группа
// по своему тестовому адресу), а не лаунчер по цели из настроек. Тот же знак,
// что в LxBox; цифра при этом приглушена.
const serversCoreDelayPrefix = "~"

// serversDelayPendingText — что стоит в ячейке, пока идёт замер.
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

// serversDelayColor красит замер по качеству связи: до 150 мс, до 300, дальше.
func serversDelayColor(delay int64) fyne.ThemeColorName {
	switch {
	case delay == -1:
		return theme.ColorNameError
	case delay <= 0:
		return uitheme.ColorMuted
	case delay < 150:
		return theme.ColorNameSuccess
	case delay < 300:
		return theme.ColorNameWarning
	default:
		return uitheme.ColorSlow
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

// serversNodeDetails — подробности строки: знак режима у группы и куски текста.
//
// Пусто — узла нет в конфиге либо это служебный outbound.
//
// Конфиг берётся по scope (effectiveNodeConfigPath): вкладка Remote описывает
// ядро удалённой машины, и узлы, существующие только там (её endpoint'ы,
// её локальные источники), в локальном bin/config.json не найдутся — подпись
// молча пропадала.
func serversNodeDetails(ac *core.AppController, proxyInfo api.ProxyInfo, scope services.ProxyScope) (mark string, parts []string) {
	if ac == nil || ac.FileService == nil {
		return "", nil
	}
	node := wizardbusiness.LoadConfigNodes(effectiveNodeConfigPath(ac, scope)).Lookup(proxyInfo.Name)
	if node == nil || node.IsService() {
		return "", nil
	}
	if node.IsGroup() {
		mark, text := groupDetails(node, proxyInfo.NowOrEmpty())
		return mark, []string{text}
	}
	parts = node.SubtitleParts()
	if strings.EqualFold(node.Type, configtypes.SchemeTailscale) {
		return "", tailscaleDetails(ac, node, proxyInfo.Name, scope, parts)
	}
	return "", parts
}

// tailscaleDetails — подробности узла Tailscale: роль узла в tailnet
// (SPEC 157). У обычного узла подзаголовок описывает транспорт, а у
// Tailscale транспорт один и тот же, и единственное, что отличает узлы
// друг от друга в списке, — через чей выход идёт трафик:
//
//	tailscale ‣ gl-mt2500 · direct 31.184.97.44:41641 — выход через машину
//	                        tailnet и путь до неё (SPEC 158);
//	tailscale · exit node   — сам узел анонсируется выходом;
//	tailscale               — выхода нет (трафик только в tailnet).
//
// Выход берётся с живого статуса ядра — он говорит, через кого трафик идёт
// СЕЙЧАС; без статуса (ядро не запущено, снимка нет) — из `exit_node`
// собранного конфига, то есть то, что будет после запуска. Разделитель тот
// же, что у группы перед выбранным узлом: смысл тот же — «идёт через».
// Путь (direct / peer relay / relay <регион>) — из того же снимка потока,
// только у живого выхода; пока ядро выходу не писало, пути нет и хвоста нет.
func tailscaleDetails(ac *core.AppController, node *wizardbusiness.ConfigNode, tag string, scope services.ProxyScope, base []string) []string {
	if adv, _ := node.Raw["advertise_exit_node"].(bool); adv {
		return append(base, locale.T("exit node"))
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
	base[len(base)-1] += " " + groupNowSeparator + " " + exit
	if path != "" {
		base = append(base, path)
	}
	return base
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

// groupDetails описывает группу: знак режима (icons.Mark…) и текст «режим, размер
// пула: текущий выбор».
//
// now — тег узла, который группа держит активным (Clash API, поле "now").
// Он важнее набора флагов: состав пула виден в «Info» и меняется редко, а
// выбор меняется на каждом замере, и именно через него идёт трафик. Флаги
// членов показываются только когда выбор неизвестен — иначе строка была бы
// пустой там, где ядро ещё не отчиталось.
func groupDetails(node *wizardbusiness.ConfigNode, now string) (mark, text string) {
	mark, mode := groupModeLabel(node)
	n := len(node.GroupMembers)
	switch {
	case mark == icons.MarkManual:
		text = locale.Tf("Manual choice, one of %d", n)
	case mark == icons.MarkHold:
		text = locale.Tf("Hold, one of %d", n)
	case mark == icons.MarkFailover:
		text = locale.Tf("Failover, one of %d", n)
	case mark == icons.MarkBalancer:
		text = locale.Tf("Balancer over %d", n)
	case mode == locale.T("fastest"):
		text = locale.Tf("Fastest of %d", n)
	default: // незнакомый режим показывается как есть
		text = fmt.Sprintf("%s, %d", mode, n)
	}
	if now = strings.TrimSpace(now); now != "" {
		return mark, text + ": " + now
	}
	if badges := poolBadges(node.GroupMembers); badges != "" {
		text += " " + badges
	}
	return mark, text
}

// groupModeLabel подбирает знак и подпись режима отбора.
//
// Тип outbound'а («urltest») говорит лишь о том, что ядро само выбирает узел,
// но НЕ как именно: у urltest есть собственное поле `mode` (расширение форка,
// SPEC 088) — «round_robin» раздаёт трафик по пулу, «least_test» держит один
// самый быстрый. Раньше подзаголовок читал только тип, и смена режима на
// экране никак не отражалась.
func groupModeLabel(node *wizardbusiness.ConfigNode) (mark, mode string) {
	if node.Type != "urltest" {
		// selector — выбор делает пользователь, режима отбора нет. В списке
		// серверов такие группы обычно не показываются (селекторы уходят
		// наверх, в выбор группы), но ветка нужна: значок обязан отличаться
		// от round_robin, иначе типы стали бы неразличимы. Она отрабатывает
		// на вложенных селекторах — например, когда группа «vpn ②» держит
		// активным «proxy-out», который сам является selector'ом.
		//
		return icons.MarkManual, ""
	}

	raw, _ := node.Raw["mode"].(string)
	return wizardbusiness.GroupModeLabel(raw, node.Raw["tolerance"])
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
