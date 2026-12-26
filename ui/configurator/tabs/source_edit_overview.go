package tabs

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/debuglog"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/uitheme"
	"singbox-launcher/ui/components"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
)

// buildOverviewTab — read-only сводка по source: identity, status, headers,
// quota. Содержимое pere-render'ится при `refreshOverviewTab` (вызывается
// при открытии вкладки и после Refresh-кнопки).
//
// У окна УЗЛА контейнера (непустой nodeLink.Tag) sourceIndex указывает на
// папку, поэтому сводка строится по самому узлу, найденному по адресу, —
// иначе обзор узла показывал папку: её тип, имя и «Nodes: N».
//
// Возвращает (rootCanvas, refresh).
func buildOverviewTab(presenter *wizardpresentation.WizardPresenter, sourceAt func() int, nodeLink corestate.NodeLink) (fyne.CanvasObject, func()) {
	body := container.New(layout.NewCustomPaddedVBoxLayout(theme.InnerPadding()))
	scroll := container.NewVScroll(body)
	scroll.SetMinSize(fyne.NewSize(0, sourceEditSettingsScrollMinH))
	// Scrollbar gutter справа — чтобы контент не прижимался к скролл-баре.
	gutter := components.NewScrollGutter()
	rootWithGutter := container.NewBorder(nil, nil, nil, gutter, scroll)

	refresh := func() {
		t0 := time.Now()
		defer func() {
			debuglog.DebugLog("buildOverviewTab: refresh took %v", time.Since(t0))
		}()
		body.Objects = body.Objects[:0]
		m := presenter.Model()
		at := sourceAt()
		if at < 0 {
			body.Add(widget.NewLabel(locale.T("No meta yet — press Refresh to fetch this subscription.")))
			body.Refresh()
			return
		}
		if strings.TrimSpace(nodeLink.Tag) != "" {
			node := wizardbusiness.NodeByLink(m, nodeLink)
			if node == nil {
				body.Refresh()
				return
			}
			appendNodeOverview(body, *node)
			body.Refresh()
			return
		}
		src := m.Sources[at]

		// === Identity ===
		card := addInfoCard(body, locale.T("Status"))
		// Тип — по виду источника. Раньше их было два и подпись сводилась к
		// «подписка или сервер»; в v7 видов пять, и назвать цепочку
		// подпиской значило бы соврать в первой же строке обзора.
		typeLabel := sourceKindLabel(src.Kind)
		card.Add(locale.T("Type"), typeLabel)
		card.Add(locale.T("ID"), src.ID)
		if src.URL != "" {
			card.Add(locale.T("URL"), src.URL)
		}
		if src.Origin != nil && src.Origin.Raw != "" {
			card.Add(locale.T("Origin"), src.Origin.Raw)
		}
		// Тег и подпись — разные строки: раньше их роль делило одно поле,
		// и по обзору нельзя было понять, на что сошлётся правило.
		if tag := src.Tag; tag != "" {
			card.Add(locale.T("Node tag"), tag)
		}
		if src.Name != "" {
			card.Add(locale.T("Name"), src.Name)
		}
		if src.Label != "" {
			card.Add(locale.T("Label"), src.Label)
		}
		card.Add(locale.T("Enabled"), yesNo(src.Enabled))

		// Диагностика fetch'а есть только у подписки: внешним владельцем
		// состава больше никто не обладает. Остальным видам показываем их
		// состав и запись хранилища — и НЕ предлагаем «нажать Refresh»:
		// обновлять папку или цепочку неоткуда, и такая подпись отправляла
		// бы пользователя искать кнопку, которой нет.
		if src.Kind != corestate.SourceKindSubscription {
			lbl := fynewidget.NewLabel(locale.T("Server source — meta is not collected (only fetched per subscription)."))
			lbl.Importance = widget.LowImportance
			lbl.Wrapping = fyne.TextWrapWord
			body.Add(lbl)
			if len(src.Nodes) > 0 {
				body.Add(fynewidget.NewSettingsBlock("", fynewidget.NewSettingsRow(sourceNodesHeader(src.Nodes), "", nil)))
			}
			appendStorageRecordSection(body, src)
			body.Refresh()
			return
		}

		meta := diagOf(&src)
		if meta == nil {
			lbl := fynewidget.NewLabel(locale.T("No meta yet — press Refresh to fetch this subscription."))
			lbl.Importance = widget.LowImportance
			lbl.Wrapping = fyne.TextWrapWord
			body.Add(lbl)
			appendStorageRecordSection(body, src)
			body.Refresh()
			return
		}

		// === Status (fetch history) ===
		card.Add(locale.T("Last status"), formatStatusBadge(meta))
		if at := meta.lastAttemptAt(); at != "" {
			card.Add(locale.T("Last fetched"),
				fmt.Sprintf("%s (%s)", localTime(at), formatLastFetched(meta)))
		}
		if st := src.UpdateStatus; st != nil {
			if st.HTTPStatusCode > 0 {
				card.Add(locale.T("HTTP status"), fmt.Sprintf("%d", st.HTTPStatusCode))
			}
			if st.RawBodyBytes > 0 {
				card.Add(locale.T("Body size"), humanizeBytes(st.RawBodyBytes))
			}
		}
		if meta.nodesCount() > 0 {
			card.Add(locale.T("Nodes fetched"), strconv.Itoa(meta.nodesCount()))
		}
		if c := meta.errorCount(); c > 0 {
			card.Add(locale.T("Error count"), fmt.Sprintf("%d", c))
		}
		if msg := meta.lastErrorMsg(); msg != "" {
			card.Add(locale.T("Last error"), locale.T(msg))
		}

		// === Headers ===
		hdr := src.Meta
		if hdr == nil {
			hdr = &corestate.SubMeta{}
		}
		hasHeaders := hdr.ProfileTitle != "" || hdr.ProfileUpdateIntervalHours > 0 ||
			hdr.SupportURL != "" || hdr.ProfileWebPageURL != "" || hdr.ContentDispositionFilename != ""
		if hasHeaders {
			card = addInfoCard(body, locale.T("Subscription metadata (HTTP headers)"))
			if hdr.ProfileTitle != "" {
				card.Add(locale.T("Profile title"), hdr.ProfileTitle)
			}
			if hdr.ProfileUpdateIntervalHours > 0 {
				card.Add(locale.T("Update interval"),
					fmt.Sprintf("%dh", hdr.ProfileUpdateIntervalHours))
			}
			if hdr.SupportURL != "" {
				card.Add(locale.T("Support URL"), hdr.SupportURL)
			}
			if hdr.ProfileWebPageURL != "" {
				card.Add(locale.T("Web page"), hdr.ProfileWebPageURL)
			}
			if hdr.ContentDispositionFilename != "" {
				card.Add(locale.T("Content-Disposition filename"), hdr.ContentDispositionFilename)
			}
		}

		// === Сообщение провайдера (announce) ===
		//
		// Заголовок `announce` мы разбирали и раньше, но показывали только в
		// диалоге ошибки и значком в списке: подписка, которая ФЕТЧИТСЯ
		// успешно и при этом отдаёт «⚠️ Произошла ошибка при получении
		// подписки», выглядела здоровой, а её сообщение не показывалось нигде.
		//
		// Показывается КАК ДАННЫЕ: чужой текст, без интерпретации и без
		// превращения в наш вывод, обрезанный до вменяемой длины (провайдер не
		// обязан быть краток). Отдельной секцией, а не строкой в блоке
		// заголовков: это обращение к пользователю, а не техническое поле.
		if msg := providerAnnounceText(meta); msg != "" {
			card = addInfoCard(body, locale.T("Provider message"))
			card.Add(locale.T("Announcement"), msg)
			if a := meta.providerAnnounce(); a != nil && a.URL != "" {
				card.Add(locale.T("Announcement URL"), a.URL)
			}
		}

		// === Quota ===
		if ui := meta.userInfo(); ui != nil && (ui.TotalBytes > 0 || ui.ExpireUnix > 0) {
			card = addInfoCard(body, locale.T("Traffic quota"))
			if ui.TotalBytes > 0 {
				used := ui.UploadBytes + ui.DownloadBytes
				remaining := ui.TotalBytes - used
				if remaining < 0 {
					remaining = 0
				}
				card.Add(locale.TN(1, "Used"), humanizeBytes(used))
				card.Add(locale.T("Total"), humanizeBytes(ui.TotalBytes))
				card.Add(locale.T("Remaining"), humanizeBytes(remaining))
				if pct := quotaPercentage(meta); pct > 0 {
					bar := widget.NewProgressBar()
					bar.SetValue(pct)
					card.AddObject("", bar)
				}
			}
			if ui.ExpireUnix > 0 {
				expireAt := time.Unix(ui.ExpireUnix, 0)
				card.Add(locale.T("Expires"),
					fmt.Sprintf("%s (%s)", expireAt.Format("2006-01-02 15:04"), formatExpire(meta)))
			}
		}

		// === Диагностика разбора ===
		//
		// SPEC 116 W11: список причин деградации переехал сюда со вкладки
		// Preview. Там его место заняли ⚠-строки самих записей — они точнее,
		// потому что привязаны к записи; сюда же собрано то, что к ОДНОЙ
		// записи не привязывается: обрезка капом, потери при merge,
		// нерезолвнутые члены групп.
		if reasons := fetchWarningTexts(src.UpdateStatus); len(reasons) > 0 {
			if block := previewParseReasonsBlock(reasons); block != nil {
				body.Add(block)
			}
		}

		// === Состав ===
		//
		// SPEC 118 Т8: блок «raw body» умер вместе с кэшем тел. Тела теперь
		// материализованы поузлово, и честный ответ на «что за подписка» —
		// её СОСТАВ, а не байты ответа сервера.
		//
		// SPEC 116 W11: поузловой список «тег → origin.raw» здесь убран —
		// он дублировал вкладку Preview хуже неё самой (без галок, без
		// операций, без причин), а состав узнают там. Осталась строка счёта,
		// и в ней неразобранные записи названы отдельным слагаемым.
		body.Add(fynewidget.NewSettingsBlock("", fynewidget.NewSettingsRow(sourceNodesHeader(src.Nodes), "", nil)))

		// === Сырой ответ подписки по требованию ===
		//
		// Не кэш: тело подписки в состоянии не живёт и жить не будет (SPEC 118
		// Т8). Кнопка скачивает ответ ЗАНОВО и показывает его как есть —
		// диагностика «что вообще прислал провайдер», когда состав выглядит
		// не так, как ожидалось. Узлы при этом не трогаются вовсе: это показ,
		// а не обновление.
		appendRawBodySection(body, src.URL, subscription.SourceIdentity{
			UserAgent: src.IdentityUserAgent(),
			HWID:      src.IdentityHWID(),
			SendHWID:  src.IdentitySendHWID(),
			HashModel: src.IdentityHashDeviceModel(),
		})

		appendStorageRecordSection(body, src)

		body.Refresh()
	}

	// Lazy: НЕ вызываем refresh() здесь. Overview по дефолту неактивный таб
	// (Settings — первый в NewAppTabs), а refresh() читает состав узлов +
	// DecodeSubscriptionContent для подписки с 1 MB Xray JSON body — это
	// ~10 сек на открытии окна. Refresh вызывается из tabs.OnSelected когда
	// юзер реально кликает Overview. До этого таб показывает пустой VBox.
	return rootWithGutter, refresh
}

// appendStorageRecordSection — блок «как источник записан в state.json»:
// каноническая запись v7 (SPEC 118 Т8) — ровно то, что уедет на диск, со
// всеми материализованными узлами, их origin и отметками включённости.
// Раньше этот снапшот был вкладкой JSON; переехал сюда, когда вкладка JSON
// стала показывать распакованный sing-box outbound.
func appendStorageRecordSection(body *fyne.Container, src any) {
	text := ""
	if b, err := json.MarshalIndent(src, "", "  "); err != nil {
		text = err.Error()
	} else {
		text = string(b)
	}

	// Просмотрщик JSON: только чтение, с выделением и копированием.
	// Ветка ошибки маршалинга даёт не-JSON текст — он показывается как есть.
	entry := fynewidget.NewJSONView(text)
	entryScroll := container.NewVScroll(container.NewStack(
		canvas.NewRectangle(transparentColor()),
		entry.Object(),
	))
	entryScroll.SetMinSize(fyne.NewSize(0, 240))
	body.Add(fynewidget.NewSettingsBlock(locale.T("Storage record (state.json)"), fynewidget.SettingsContent(entryScroll)))
}

// appendNodeOverview — сводка узла контейнера: его вид, тег, включённость и запись узла внутри контейнера в state.json. Полей
// контейнера (ID, имя, состав) у узла нет — их и не показываем.
func appendNodeOverview(body *fyne.Container, node corestate.Node) {
	card := addInfoCard(body, locale.T("Status"))
	card.Add(locale.T("Type"), sourceKindLabel(node.Kind))
	if node.Origin != nil && node.Origin.Raw != "" {
		card.Add(locale.T("Origin"), node.Origin.Raw)
	}
	if tag := node.Tag; tag != "" {
		card.Add(locale.T("Node tag"), tag)
	}
	card.Add(locale.T("Enabled"), yesNo(node.Enabled))
	appendStorageRecordSection(body, node)
}

// sectionHeader — заголовок раздела, тем же видом, что у блока настроек.
func sectionHeader(text string) *fynewidget.Label {
	l := fynewidget.NewLabel(text)
	l.TextStyle = uitheme.Heading
	l.Importance = widget.LowImportance
	return l
}

// providerAnnounceText — сообщение провайдера из метаданных источника; пусто,
// если провайдер ничего не присылал.
//
// Обрезка и схлопывание переносов — в state.AnnounceMessage: правило одно на
// все поверхности (Overview, Preview, пометка Sources, отчёт «Итога»), и
// разъехаться им нельзя.
func providerAnnounceText(meta *sourceDiag) string {
	if meta == nil {
		return ""
	}
	return meta.providerAnnounce().AnnounceMessage()
}

// addInfoCard добавляет блок сведений; строки кладут в отданный список.
func addInfoCard(body *fyne.Container, title string) *fynewidget.InfoList {
	block, list := fynewidget.NewInfoBlock(title)
	body.Add(block)
	return list
}

// localTime — время записи по часам этого компьютера; непонятное — как есть.
func localTime(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.Local().Format("2006-01-02 15:04")
}

func yesNo(on bool) string {
	if on {
		return locale.T("Yes")
	}
	return locale.T("No")
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// sourceKindLabel — подпись вида источника для обзора.
//
// Подписи взяты существующие (они уже живут в списке источников и в
// подсказках) — новых для W6 не заводится: правило ui-visuals-approve-first.
func sourceKindLabel(kind corestate.SourceKind) string {
	switch kind {
	case corestate.SourceKindServer:
		return locale.T("Server")
	case corestate.SourceKindChain:
		return locale.T("chain")
	case corestate.SourceKindAuto:
		return locale.T("group")
	case corestate.SourceKindFolder:
		return locale.T("Group")
	default:
		return locale.T("Subscription")
	}
}
