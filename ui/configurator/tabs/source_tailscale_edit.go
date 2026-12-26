// File source_tailscale_edit.go — роль узла Tailscale в tailnet у ГОТОВОГО
// узла-сервера (SPEC 157).
//
// Зачем отдельно от конструктора «Add server → Tailscale». Конструктор
// спрашивает роль один раз при создании, а меняется она потом: сегодня узел
// ходит через чужой выход (`exit_node`), завтра его самого делают выходом
// (`advertise_exit_node`), послезавтра выход меняют на другую машину. До
// этого блока единственным путём была правка JSON руками — и правка
// происхождения, на которой узел ломался (origin JSON записывался как
// `uri`, Regen падал на «no scheme»).
//
// Что редактируется. Ровно два поля роли:
//
//	advertise_exit_node — быть выходом для других машин tailnet;
//	exit_node           — чей выход использовать (имя или IP машины).
//
// `exit_node_allow_lan_access` формой не правится: форк tailscale в ядре
// маршрутов выхода и «LAN-защиты» в систему не ставит (sing-box ведёт
// маршрутизацию сам), так что поле на трафик не влияет. Локальную сеть мимо
// выхода пускает пресет шаблона «Private IPs» — пакет до неё в узел вообще
// не попадает. Пришедшее из JSON значение форма не трогает, пока у узла есть
// exit_node (см. applyTailscaleRole).
//
// Две роли исключают друг друга: ядро отказывается стартовать с
// `advertise_exit_node` и непустым `exit_node` разом (protocol/tailscale/
// endpoint.go — «cannot advertise an exit node and use an exit node at the
// same time»); проверка живёт в NewEndpoint, то есть `sing-box check` её не
// ловит — падает только запуск (ловушка chain-check-misses-start-errors).
// Поэтому форма не даёт собрать такую пару: галка «быть выходом» гасит
// строку «пользоваться выходом» и снимает её поля с тела, как и
// конструктор.
//
// `accept_routes` — галка под строкой Exit node, та же, что в окне
// добавления: пропущенную там иначе включали бы только правкой JSON.
//
// Остальные поля узла (ключ, hostname, маршруты, теги ACL) здесь не
// правятся: они задаются при создании или в JSON, и менять их у живого узла
// значит перерегистрировать машину — не то, что делают походя из Settings.
package tabs

import (
	"encoding/json"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/registry"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizardmodels "singbox-launcher/ui/configurator/models"
	"singbox-launcher/ui/configurator/tailscaledoc"
	"singbox-launcher/ui/configurator/tailscalewidgets"
)

// tailscaleBlockNoteText — пояснение под полями блока (ключ = английский
// текст, SPEC 111). Нормативно в двух вещах: роли исключают друг друга, и
// анонс сам по себе ничего не включает — его одобряют в админке tailnet.
const tailscaleBlockNoteText = "Using an exit node sends this node's traffic through another machine of the tailnet; advertising makes this node the exit for others. The two roles exclude each other. Advertising stays pending until it is approved in the tailnet admin console. The Network tab of the node window lists the exit nodes that are online now."

// tailscaleSingboxType — тип тела ядра у узла Tailscale; по нему блок
// решает, показываться ли. Схему реестра по типу даёт обратная карта
// (NodeSchemeForSingboxType), своего имени схемы форма не держит.
const tailscaleSingboxType = "tailscale"

// tailscaleRole — роль узла в tailnet в виде, пригодном для формы.
type tailscaleRole = stateedit.TailscaleRole

// tailscaleSchemeOfBody — схема реестра по типу тела, если это Tailscale.
// Пусто — блок узлу не показывается.
func tailscaleSchemeOfBody(ob map[string]interface{}) string {
	t, _ := ob["type"].(string)
	if t != tailscaleSingboxType {
		return ""
	}
	reg, err := registry.Get()
	if err != nil {
		return ""
	}
	scheme, ok := reg.NodeSchemeForSingboxType(t)
	if !ok {
		return ""
	}
	return scheme
}

// tailscaleEditableNode — у узла тело Tailscale-endpoint'а, то есть блок
// роли ему показывать осмысленно. Проверка по ТЕЛУ, а не по происхождению:
// узел мог приехать из конструктора, из вставленного JSON или из бэкапа —
// тип в теле один и тот же.
func tailscaleEditableNode(node *wizardmodels.Node) bool {
	if node == nil || len(node.Body) == 0 {
		return false
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return false
	}
	return tailscaleSchemeOfBody(ob) != ""
}

// tailscaleBuildAdditionsJSON — поля, которые сборка допишет к телу узла
// Tailscale, текстом для вкладки JSON: сама вкладка показывает хранимое тело.
// Не Tailscale или дописывать нечего — пусто.
func tailscaleBuildAdditionsJSON(body []byte, tag, stateDirID, remoteRoot string) string {
	var ob map[string]interface{}
	if err := json.Unmarshal(body, &ob); err != nil {
		return ""
	}
	scheme := tailscaleSchemeOfBody(ob)
	if scheme == "" {
		return ""
	}
	adds := config.TailscaleBuildAdditions(ob, scheme, tag, stateDirID, remoteRoot)
	if len(adds) == 0 {
		return ""
	}
	raw, err := json.MarshalIndent(adds, "", "  ")
	if err != nil {
		return ""
	}
	return string(raw)
}

// readTailscaleRole достаёт роль из тела узла.
func readTailscaleRole(node *wizardmodels.Node) tailscaleRole {
	var ob map[string]interface{}
	if node != nil {
		_ = json.Unmarshal(node.Body, &ob) // не разобралось — роль пуста
	}
	return stateedit.TailscaleRoleOf(ob)
}

// applyTailscaleRole записывает роль в тело узла (stateedit.WriteTailscaleRole —
// та же, что у Debug API): прочие поля целы, выключенное поле удаляется, роли
// исключают друг друга. Ошибка — откат: вызывающий показывает причину.
func applyTailscaleRole(node *wizardmodels.Node, r tailscaleRole) error {
	if !tailscaleEditableNode(node) {
		return fmt.Errorf("%s", locale.T("Node has no body to edit"))
	}
	return wizardbusiness.BodyRefusalText(stateedit.WriteTailscaleRole(node, r), nil)
}

// tailscaleBlock — блок роли в tailnet в форме узла: виджеты плюс
// перечитывание из узла. Отдельный тип по той же причине, что и awgBlock:
// состояние блока живёт своей жизнью и перечитывается после Regen.
type tailscaleBlock struct {
	advExit  *fynewidget.Switch
	exitNode *widget.Entry
	// acceptRts — «Accept routes» под строкой Exit node; от роли выхода не зависит.
	acceptRts *fynewidget.Switch
	taildrop  *fynewidget.Switch
	// Настройки Taildrop записи узла (SPEC 179): действуют при разрешённом Taildrop.
	commands   *fynewidget.Switch
	autosave   *fynewidget.Switch
	doubleCopy *widget.Select
	// doubleCopyRow скрыт, когда жеста нет: удалённая машина, платформа без него.
	doubleCopyRow *fynewidget.SettingsRow
	// doubleCopyChoices — устройства работающего узла; ok=false — жеста нет.
	doubleCopyChoices func() ([]corestate.TaildropPeer, bool)
	// doubleCopyPeers — подпись варианта выбора → устройство.
	doubleCopyPeers map[string]corestate.TaildropPeer
	// exitRow — строка, которую гасит галка «быть выходом».
	exitRow *fynewidget.SettingsRow
	// content — всё, что блок добавляет в форму, одним объектом.
	content *fynewidget.SettingsBlock
	// syncing — идёт программная запись значений; обработчики не считают её
	// правкой пользователя.
	syncing bool
}

// newTailscaleBlock собирает блок роли для узла.
//
// nodeRef отдаёт узел рабочей копии (правки буферизуются до Save, как и всё
// в этом окне), onApplied зовётся после успешной записи в тело — форма по
// нему перерисовывает вкладку JSON и помечает состояние изменённым.
func newTailscaleBlock(
	nodeRef func() *wizardmodels.Node,
	win fyne.Window,
	remoteTarget bool,
	doubleCopyChoices func() ([]corestate.TaildropPeer, bool),
	onApplied func(),
) *tailscaleBlock {
	b := &tailscaleBlock{doubleCopyChoices: doubleCopyChoices}

	b.exitNode = widget.NewEntry()
	b.exitNode.SetPlaceHolder(locale.T("machine name or tailnet IP of the exit node — empty: no exit node"))

	// Правка пишется в узел сразу, без отдельной кнопки: узел живёт в
	// рабочей копии до Save окна, и вторая кнопка «применить» спрашивала бы
	// дважды об одном. Отказ санитайзера показывается диалогом: поля
	// формы — галки и одна строка, посимвольной «недописанности» у них нет.
	commit := func() {
		if b.syncing {
			return
		}
		node := nodeRef()
		if node == nil {
			return
		}
		if err := applyTailscaleRole(node, b.values()); err != nil {
			dialog.ShowError(err, win)
			b.load(node)
			return
		}
		if onApplied != nil {
			onApplied()
		}
	}
	b.exitNode.OnChanged = func(string) { commit() }
	b.advExit = fynewidget.NewSwitch(func(bool) {
		b.syncExitRole()
		commit()
	})

	b.acceptRts = fynewidget.NewSwitch(func(bool) { commit() })

	b.taildrop = fynewidget.NewSwitch(func(bool) {
		b.syncTaildrop()
		commit()
	})
	// Настройки записи пишутся в узел рабочей копии мимо тела: в конфиг они не идут.
	recordEdit := func(apply func(n *wizardmodels.Node)) {
		if b.syncing {
			return
		}
		node := nodeRef()
		if node == nil {
			return
		}
		apply(node)
		if onApplied != nil {
			onApplied()
		}
	}
	b.commands = fynewidget.NewSwitch(func(on bool) {
		recordEdit(func(n *wizardmodels.Node) { n.DisableTaildropCommands = !on })
	})
	b.autosave = fynewidget.NewSwitch(func(on bool) {
		recordEdit(func(n *wizardmodels.Node) { n.DisableTaildropAutosave = !on })
	})
	b.doubleCopy = widget.NewSelect(nil, func(choice string) {
		recordEdit(func(n *wizardmodels.Node) {
			n.TaildropDoubleCopy = nil
			if peer, ok := b.doubleCopyPeers[choice]; ok {
				n.TaildropDoubleCopy = &peer
			}
		})
	})
	field := func(o fyne.CanvasObject) fyne.CanvasObject { return fynewidget.FixedWidth(sourceFieldWidth, o) }
	b.doubleCopyRow = fynewidget.NewSettingsRow(locale.T("Send double copy to"), "", field(b.doubleCopy))
	documented := func(name string, sw *fynewidget.Switch, url string) *fynewidget.SettingsRow {
		row := fynewidget.NewSettingsRow(name, "", container.NewHBox(container.NewCenter(tailscaledoc.Button(url)), sw))
		row.Switch = sw
		return row
	}
	editAWG := widget.NewButton(locale.T("Edit AWG profile"), func() {
		node := nodeRef()
		if node == nil {
			return
		}
		var ob map[string]interface{}
		if err := json.Unmarshal(node.Body, &ob); err != nil {
			dialog.ShowError(err, win)
			return
		}
		editor := tailscalewidgets.NewProfileEditor(nil)
		editor.Parent = win
		editor.Load(ob["awg"])
		carriers := tailscalewidgets.NewCarriersEditor(ob, nil)
		dialog.ShowCustomConfirm(locale.T("AWG profile"), locale.T("Save"), locale.T("Cancel"), container.NewVScroll(container.NewVBox(editor.Box, carriers.Box)), func(save bool) {
			if !save {
				return
			}
			profile, err := editor.Value()
			if err != nil {
				dialog.ShowError(err, win)
				return
			}
			if profile == nil {
				delete(ob, "awg")
			} else {
				ob["awg"] = profile
			}
			if err := carriers.Apply(ob); err != nil {
				dialog.ShowError(err, win)
				return
			}
			scheme := tailscaleSchemeOfBody(ob)
			fields := []string{"awg", "underlay_mode", "wireguard_dialer", "derp_dialer", "derp_region", "derp_servers", "disable_control_derp_servers"}
			if err := wizardbusiness.BodyRefusalText(stateedit.WriteBody(node, scheme, ob, fields), nil); err != nil {
				dialog.ShowError(err, win)
				return
			}
			if onApplied != nil {
				onApplied()
			}
		}, win)
	})
	commands := fynewidget.NewSettingsRow(locale.T("Accept clipboard and links from my devices"), "", b.commands)
	autosave := fynewidget.NewSettingsRow(locale.T("Save received files to Downloads"), "", b.autosave)
	// Буфер, ссылки и Downloads — этого компьютера, узлу удалённой машины они ни к чему.
	commands.Hidden, autosave.Hidden = remoteTarget, remoteTarget
	b.exitRow = fynewidget.NewSettingsRow(locale.T("Exit node"), "", container.NewHBox(
		container.NewCenter(tailscaledoc.Button(tailscaledoc.UseExitNodeURL)), field(b.exitNode)))
	// Переключатель роли стоит НАД тем, что от него зависит: скрытая им
	// строка лежит ниже, и переключение не двигает его из-под курсора.
	b.content = fynewidget.NewSettingsBlock(locale.T("Tailscale"),
		editAWG,
		documented(locale.T("Advertise this node as an exit node"), b.advExit, tailscaledoc.AdvertiseExitURL),
		b.exitRow,
		documented(locale.T("Accept routes advertised by other nodes"), b.acceptRts, tailscaledoc.SubnetRoutesURL),
		documented(locale.T("Allow Taildrop (send and receive files)"), b.taildrop, tailscaledoc.TaildropURL),
		commands,
		autosave,
		b.doubleCopyRow,
	).WithNote(locale.T(tailscaleBlockNoteText))
	return b
}

// values — что сейчас набрано в форме.
func (b *tailscaleBlock) values() tailscaleRole {
	return tailscaleRole{
		AdvertiseExit: b.advExit.Checked,
		ExitNode:      b.exitNode.Text,
		AllowTaildrop: b.taildrop.Checked,
		AcceptRoutes:  b.acceptRts.Checked,
	}
}

// load перечитывает роль из узла: открытие окна, отказ записи, пересборка
// тела кнопкой Regen происхождения или правкой вкладки JSON.
func (b *tailscaleBlock) load(node *wizardmodels.Node) {
	r := readTailscaleRole(node)
	b.syncing = true
	b.advExit.SetChecked(r.AdvertiseExit)
	b.exitNode.SetText(r.ExitNode)
	b.taildrop.SetChecked(r.AllowTaildrop)
	b.acceptRts.SetChecked(r.AcceptRoutes)
	if node != nil {
		b.commands.SetChecked(!node.DisableTaildropCommands)
		b.autosave.SetChecked(!node.DisableTaildropAutosave)
		b.loadDoubleCopy(node.TaildropDoubleCopy)
	}
	b.syncing = false
	b.syncExitRole()
	b.syncTaildrop()
}

// loadDoubleCopy заполняет выбор устройства: устройства статуса и уже выбранное,
// которого в статусе нет (ядро не запущено). Зовётся при поднятом syncing.
func (b *tailscaleBlock) loadDoubleCopy(current *corestate.TaildropPeer) {
	var peers []corestate.TaildropPeer
	supported := false
	if b.doubleCopyChoices != nil {
		peers, supported = b.doubleCopyChoices()
	}
	if !supported {
		b.doubleCopyRow.Hidden = true
		b.content.Refresh()
		return
	}
	b.doubleCopyRow.Hidden = false
	b.content.Refresh()
	none := locale.T("Not selected")
	options := []string{none}
	b.doubleCopyPeers = map[string]corestate.TaildropPeer{}
	selected := none
	add := func(p corestate.TaildropPeer) {
		label := p.PeerName
		if label == "" {
			label = p.PeerID
		}
		if _, dup := b.doubleCopyPeers[label]; dup {
			label += " (" + p.PeerID + ")"
		}
		b.doubleCopyPeers[label] = p
		options = append(options, label)
		if current != nil && current.PeerID == p.PeerID {
			selected = label
		}
	}
	found := false
	for _, p := range peers {
		add(p)
		found = found || (current != nil && current.PeerID == p.PeerID)
	}
	if current != nil && !found {
		add(*current)
	}
	b.doubleCopy.SetOptions(options)
	b.doubleCopy.SetSelected(selected)
}

// syncTaildrop — настройки действуют только при разрешённом Taildrop.
func (b *tailscaleBlock) syncTaildrop() {
	for _, set := range []interface {
		Enable()
		Disable()
	}{b.commands, b.autosave, b.doubleCopy} {
		if b.taildrop.Checked {
			set.Enable()
		} else {
			set.Disable()
		}
	}
}

// syncExitRole гасит строку чужого выхода, пока узел сам анонсируется
// выходом: ядро обе роли разом не принимает (см. шапку файла).
func (b *tailscaleBlock) syncExitRole() {
	b.exitRow.Hidden = b.advExit.Checked
	b.content.Refresh()
}
