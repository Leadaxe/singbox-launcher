// File source_identity_block.go — блок «Subscription identification» в форме
// подписки: User-Agent и HWID ИМЕННО ЭТОЙ подписки.
//
// # Зачем per-source, если те же настройки есть глобально
//
// Провайдеры делают с этими двумя полями разное, и оба раза одной глобальной
// пары не хватает:
//
//   - ВЕТВЯТ выдачу по User-Agent — одна ссылка отдаёт разным клиентам разные
//     тела (у Liberty под UA лаунчера приезжает sing-box-ветка с прямыми
//     узлами, под UA Happ — Xray-конфиги, включая рабочие BYPASS через
//     socks5-релей). Подменить UA глобально ради одной подписки значит
//     сломать выдачу остальным, которые под нашим UA отвечают правильно;
//   - ПРИВЯЗЫВАЮТ подписку к устройству по HWID и считают лимит устройств.
//     Один HWID на все подписки не даёт развести устройства между разными
//     провайдерами.
//
// # «Как в системе» — явной галкой, а не пустотой
//
// У каждого поля стоит галка наследования. Пустое значение как признак
// «наследовать» читается неоднозначно: у булевых настроек «не отправлять»
// тогда неотличимо от «не задано», а у текстовых пользователь не видит, что
// именно подставится. Снятая галка открывает поле и пишет своё значение;
// поставленная — гасит поле и стирает переопределение (nil/пусто в модели).
package tabs

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	ttwidget "github.com/dweymouth/fyne-tooltip/widget"
	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/paths"
)

// Длинные тексты локализации: ключ = английский текст (SPEC 111).
const (
	// sourceIdentityHintText — зачем этот блок вообще нужен.
	sourceIdentityHintText = "Some providers return a different node list depending on the client that asks, and bind the subscription to a device by its ID. Leave “as in system” to use the global settings."
	// sourceIdentityAsSystemText — подпись галки наследования.
	sourceIdentityAsSystemText = "as in system"
	// sourceRelaysHintText — что даёт выделение служебных узлов.
	sourceRelaysHintText = "Some providers route a node through an intermediate relay. The relay is always part of the route — it shows in the node list with a gear and can be picked as a chain hop. Turn this on to also offer it in Directions, alongside regular nodes."
)

// sourceIdentityBlock — виджеты блока и их привязка к рабочей копии формы.
//
// Как и остальная форма источника, правит scratch (буфер окна), а не модель:
// в модель всё уезжает одной записью на Save.
type sourceIdentityBlock struct {
	content *fyne.Container

	uaCheck *widget.Check
	uaEntry *widget.SelectEntry

	sendCheck   *widget.Check
	sendValue   *fynewidget.Switch
	hashCheck   *widget.Check
	hashValue   *fynewidget.Switch
	hwidCheck   *widget.Check
	hwidEntry   *widget.Entry
	hwidRegenBt *ttwidget.Button

	relaysCheck *fynewidget.Switch
	// relaysInfo — сводка «сколько узлов ходят через релеи провайдера».
	// Detour у BYPASS-узла свой у каждого, списком его в форме подписки не
	// показать — отсюда счётчик (обкатка: «detour сервера всегда показывать
	// в свойствах подписки»).
	relaysInfo *widget.Label
}

// newSourceIdentityBlock собирает блок. `srcRef` отдаёт рабочую копию формы;
// nil из него = окно уже закрыто, правка никуда не пишется.
func newSourceIdentityBlock(srcRef func() *corestate.Source) *sourceIdentityBlock {
	b := &sourceIdentityBlock{}

	// --- User-Agent ---------------------------------------------------------
	// Первым пунктом — UA САМОГО ЛАУНЧЕРА: он значение по умолчанию, и без
	// него из списка нельзя было вернуться к дефолту иначе как галкой «как в
	// системе» (обкатка заход 3). Дальше — пресеты чужих клиентов из ассета.
	uaOptions := append([]string{configtypes.BuildSubscriptionUserAgent()},
		subscription.UserAgentPresets...)
	b.uaEntry = widget.NewSelectEntry(uaOptions)
	b.uaEntry.SetPlaceHolder(locale.T("client User-Agent"))
	b.uaEntry.OnChanged = func(s string) {
		if p := srcRef(); p != nil && !b.uaCheck.Checked {
			p.SetIdentityUserAgent(strings.TrimSpace(s))
		}
	}
	b.uaCheck = widget.NewCheck(locale.T(sourceIdentityAsSystemText), func(on bool) {
		if on {
			b.uaEntry.Disable()
			if p := srcRef(); p != nil {
				p.SetIdentityUserAgent("")
			}
			return
		}
		b.uaEntry.Enable()
		if p := srcRef(); p != nil {
			p.SetIdentityUserAgent(strings.TrimSpace(b.uaEntry.Text))
		}
	})

	// --- Send device ID -----------------------------------------------------
	b.sendValue = fynewidget.NewSwitch(func(on bool) {
		if p := srcRef(); p != nil && !b.sendCheck.Checked {
			v := on
			p.SetIdentitySendHWID(&v)
		}
	})
	b.sendCheck = widget.NewCheck(locale.T(sourceIdentityAsSystemText), func(on bool) {
		if on {
			b.sendValue.Disable()
			if p := srcRef(); p != nil {
				p.SetIdentitySendHWID(nil)
			}
			return
		}
		b.sendValue.Enable()
		if p := srcRef(); p != nil {
			v := b.sendValue.Checked
			p.SetIdentitySendHWID(&v)
		}
	})

	// --- Hash device model --------------------------------------------------
	b.hashValue = fynewidget.NewSwitch(func(on bool) {
		if p := srcRef(); p != nil && !b.hashCheck.Checked {
			v := on
			p.SetIdentityHashDeviceModel(&v)
		}
	})
	b.hashCheck = widget.NewCheck(locale.T(sourceIdentityAsSystemText), func(on bool) {
		if on {
			b.hashValue.Disable()
			if p := srcRef(); p != nil {
				p.SetIdentityHashDeviceModel(nil)
			}
			return
		}
		b.hashValue.Enable()
		if p := srcRef(); p != nil {
			v := b.hashValue.Checked
			p.SetIdentityHashDeviceModel(&v)
		}
	})

	// --- Device ID ----------------------------------------------------------
	b.hwidEntry = widget.NewEntry()
	// Своё значение генерируется ТЕМ ЖЕ способом, что глобальное — иначе
	// провайдер увидел бы ID другого формата и мог его отвергнуть.
	b.hwidRegenBt = fynewidget.NewIconButton(theme.ViewRefreshIcon(), locale.T("Regenerate"), func() {
		b.hwidEntry.SetText(locale.GenerateUUIDv4())
	})
	b.hwidRegenBt.Importance = widget.LowImportance
	// Сразу: с первой отрисовкой поле запоминает, из чего состоит.
	b.hwidEntry.ActionItem = b.hwidRegenBt
	b.hwidEntry.SetPlaceHolder(locale.T("device ID for this subscription"))
	b.hwidEntry.OnChanged = func(s string) {
		if p := srcRef(); p != nil && !b.hwidCheck.Checked {
			p.SetIdentityHWID(strings.TrimSpace(s))
		}
	}
	b.hwidCheck = widget.NewCheck(locale.T(sourceIdentityAsSystemText), func(on bool) {
		if on {
			b.hwidEntry.Disable()
			b.hwidRegenBt.Disable()
			if p := srcRef(); p != nil {
				p.SetIdentityHWID("")
			}
			return
		}
		b.hwidEntry.Enable()
		b.hwidRegenBt.Enable()
		if p := srcRef(); p != nil {
			// Своего ID ещё нет — сразу даём отдельный, иначе снятая галка
			// не меняла бы ничего до ручного ввода.
			if strings.TrimSpace(b.hwidEntry.Text) == "" {
				b.hwidEntry.SetText(locale.GenerateUUIDv4())
			}
			p.SetIdentityHWID(strings.TrimSpace(b.hwidEntry.Text))
		}
	})

	// --- Служебные узлы (релеи BYPASS) --------------------------------------
	//
	// Провайдер отдаёт конфиги, где путь к серверу идёт через промежуточный
	// socks5-релей. Сам релей существует ВСЕГДА: он часть маршрута, виден в
	// составе подписки шестерёнкой и доступен позицией цепочки. Галка решает
	// только одно — предлагать ли его в выборе Направлений наравне со
	// странами.
	b.relaysCheck = fynewidget.NewSwitch(func(on bool) {
		if p := srcRef(); p != nil {
			p.RelaysInDirections = on
		}
	})
	b.relaysInfo = widget.NewLabel("")
	b.relaysInfo.Wrapping = fyne.TextWrapWord

	text := func(name string, field fyne.CanvasObject, asSystem *widget.Check) fyne.CanvasObject {
		row := fynewidget.NewSettingsRow(name, "", asSystem)
		row.SetWide(field)
		return row
	}
	value := func(name string, sw *fynewidget.Switch, asSystem *widget.Check) fyne.CanvasObject {
		return fynewidget.NewSettingsRow(name, "", container.NewHBox(asSystem, sw))
	}
	b.content = fynewidget.NewCards(
		fynewidget.NewSettingsBlock(locale.T("Subscription identification"),
			text(locale.T("User-Agent"), b.uaEntry, b.uaCheck),
			text(locale.T("Device ID (HWID)"), b.hwidEntry, b.hwidCheck),
			value(locale.T("Send device ID"), b.sendValue, b.sendCheck),
			value(locale.T("Hash device model (privacy)"), b.hashValue, b.hashCheck),
		).WithNote(locale.T(sourceIdentityHintText)),
		fynewidget.NewSettingsBlock("",
			fynewidget.SettingsContent(b.relaysInfo),
			fynewidget.NewSettingsRow(locale.T("Offer provider relays in Directions"), locale.T(sourceRelaysHintText), b.relaysCheck),
		),
	)
	return b
}

// syncFromModel заполняет блок из рабочей копии.
//
// Галка «как в системе» стоит ровно тогда, когда переопределения нет; при
// этом поле показывает ГЛОБАЛЬНОЕ значение — чтобы было видно, что именно
// унаследовано, а не пустоту.
func (b *sourceIdentityBlock) syncFromModel(src *corestate.Source, global sourceIdentityDefaults) {
	if b == nil || src == nil {
		return
	}
	ua := strings.TrimSpace(src.IdentityUserAgent())
	b.uaCheck.SetChecked(ua == "")
	if ua == "" {
		b.uaEntry.SetText(global.UserAgent)
		b.uaEntry.Disable()
	} else {
		b.uaEntry.SetText(ua)
		b.uaEntry.Enable()
	}

	sendHWID := src.IdentitySendHWID()
	b.sendCheck.SetChecked(sendHWID == nil)
	if sendHWID == nil {
		b.sendValue.SetChecked(global.SendHWID)
		b.sendValue.Disable()
	} else {
		b.sendValue.SetChecked(*sendHWID)
		b.sendValue.Enable()
	}

	hashModel := src.IdentityHashDeviceModel()
	b.hashCheck.SetChecked(hashModel == nil)
	if hashModel == nil {
		b.hashValue.SetChecked(global.HashModel)
		b.hashValue.Disable()
	} else {
		b.hashValue.SetChecked(*hashModel)
		b.hashValue.Enable()
	}

	b.relaysCheck.SetChecked(src.RelaysInDirections)

	// Сводка по релеям: у каждого BYPASS-узла свой дозвонщик, поэтому в форме
	// подписки показываем счётчик, а конкретный detour виден в окне узла.
	relays, viaRelay := 0, 0
	for i := range src.Nodes {
		if src.Nodes[i].Service {
			relays++
		}
		if src.Nodes[i].Detour != nil {
			viaRelay++
		}
	}
	if relays == 0 {
		b.relaysInfo.Hide()
	} else {
		b.relaysInfo.SetText(locale.Tf("%d node(s) dial through %d provider relay(s)", viaRelay, relays))
		b.relaysInfo.Show()
	}

	hw := strings.TrimSpace(src.IdentityHWID())
	b.hwidCheck.SetChecked(hw == "")
	if hw == "" {
		b.hwidEntry.SetText(global.HWID)
		b.hwidEntry.Disable()
		b.hwidRegenBt.Disable()
	} else {
		b.hwidEntry.SetText(hw)
		b.hwidEntry.Enable()
		b.hwidRegenBt.Enable()
	}
}

// sourceIdentityDefaults — глобальные значения, которые показываются под
// галкой «как в системе».
type sourceIdentityDefaults struct {
	UserAgent string
	HWID      string
	SendHWID  bool
	HashModel bool
}

// currentIdentityDefaults — что подставится подписке без своих значений.
//
// Читается на каждое заполнение формы, а не кэшируется: глобальные настройки
// правятся в другом окне, и снимок протух бы молча.
func currentIdentityDefaults(dataDir paths.DataDir) sourceIdentityDefaults {
	st := locale.LoadSettings(dataDir.Bin())
	ua := strings.TrimSpace(st.SubscriptionUserAgent)
	if ua == "" {
		ua = configtypes.BuildSubscriptionUserAgent()
	}
	return sourceIdentityDefaults{
		UserAgent: ua,
		HWID:      st.HWID,
		SendHWID:  st.ShouldSendHWID(),
		HashModel: st.SubscriptionDeviceModelHashed,
	}
}
