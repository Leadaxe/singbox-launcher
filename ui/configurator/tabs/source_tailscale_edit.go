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
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/nodeflow"
	"singbox-launcher/core/config/registry"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	"singbox-launcher/internal/nodewarn"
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

// Ключи тела, которые пишет форма. Снятие любого из них санитайзером =
// ввод негоден, и тело не пишется.
const (
	tailscaleKeyAdvertiseExit   = "advertise_exit_node"
	tailscaleKeyExitNode        = "exit_node"
	tailscaleKeyDisableTaildrop = "disable_taildrop"
	// tailscaleKeyAcceptRoutes — принимать подсети, анонсированные другими
	// машинами tailnet (как галка окна добавления); выкл — поле снимается.
	tailscaleKeyAcceptRoutes = "accept_routes"
)

// tailscaleKeyExitLAN — спутник exit_node из JSON; форма его не пишет, только
// снимает вместе с выходом (см. applyTailscaleRole).
const tailscaleKeyExitLAN = "exit_node_allow_lan_access"

// tailscaleRoleKeys — те же ключи списком: порядок = порядок проверки
// отказа санитайзера.
var tailscaleRoleKeys = []string{tailscaleKeyAdvertiseExit, tailscaleKeyExitNode, tailscaleKeyDisableTaildrop, tailscaleKeyAcceptRoutes}

// tailscaleRole — роль узла в tailnet в виде, пригодном для формы.
type tailscaleRole struct {
	AdvertiseExit bool
	ExitNode      string
	// AllowTaildrop — «Allow Taildrop» (контракт 1.1.150): в теле явное
	// `disable_taildrop: false`. Поля нет — выключено: сборка эмитит true.
	AllowTaildrop bool
	// AcceptRoutes — `accept_routes: true` в теле; поля нет — выключено.
	AcceptRoutes bool
}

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
	var out tailscaleRole
	if node == nil || len(node.Body) == 0 {
		return out
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return out
	}
	out.AdvertiseExit, _ = ob[tailscaleKeyAdvertiseExit].(bool)
	out.ExitNode, _ = ob[tailscaleKeyExitNode].(string)
	out.ExitNode = strings.TrimSpace(out.ExitNode)
	if v, ok := ob[tailscaleKeyDisableTaildrop].(bool); ok && !v {
		out.AllowTaildrop = true
	}
	out.AcceptRoutes, _ = ob[tailscaleKeyAcceptRoutes].(bool)
	return out
}

// applyTailscaleRole записывает роль в тело узла.
//
// Тело правится КЛЮЧАМИ, а не пересборкой: у узла есть поля, которых форма
// не знает (auth_key, advertise_routes, listen_port…), и пересборка молча
// их бы потеряла. Снятое с формы поле УДАЛЯЕТСЯ из тела, а не пишется
// false/"": дефолт ядра тот же, а лишний ключ в теле — лишняя строка в
// конфиге и в JSON-вкладке.
//
// `exit_node_allow_lan_access` из JSON остаётся, пока у узла есть выход, и
// снимается вместе с ним: без exit_node его снял бы реестр (`requires`).
//
// Ошибка = ОТКАТ: узел остаётся прежним, вызывающий показывает причину.
func applyTailscaleRole(node *wizardmodels.Node, r tailscaleRole) error {
	if node == nil || len(node.Body) == 0 {
		return fmt.Errorf("%s", locale.T("Node has no body to edit"))
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return err
	}
	delete(ob, tailscaleKeyAdvertiseExit)
	delete(ob, tailscaleKeyExitNode)
	if r.AdvertiseExit {
		// Роли взаимоисключающие: на анонсе чужой выход в тело не пишется,
		// даже если строка осталась заполненной с прошлого состояния галки.
		ob[tailscaleKeyAdvertiseExit] = true
	} else if exit := strings.TrimSpace(r.ExitNode); exit != "" {
		ob[tailscaleKeyExitNode] = exit
	}
	if _, hasExit := ob[tailscaleKeyExitNode]; !hasExit {
		delete(ob, tailscaleKeyExitLAN)
	}
	// «Allow Taildrop»: вкл — явное false, выкл — поле снимается (тело без
	// поля и значит «выключено», контракт 1.1.150).
	delete(ob, tailscaleKeyDisableTaildrop)
	if r.AllowTaildrop {
		ob[tailscaleKeyDisableTaildrop] = false
	}
	delete(ob, tailscaleKeyAcceptRoutes)
	if r.AcceptRoutes {
		ob[tailscaleKeyAcceptRoutes] = true
	}
	return writeTailscaleBody(node, ob)
}

// writeTailscaleBody — единственная запись тела формой.
//
// Тело проходит `nodeflow.Sanitize` → `nodeflow.Emit`, как на всех
// остальных входах, и коды узла пересчитываются по тому же реестру.
// Вердикт уровня узла (`Drop`) — ОТКАТ; снятый санитайзером ключ формы —
// отказ с текстом кода (awgRejectedInput — общий с блоком обфускации).
//
// У узла с источником-телом (вид `json`) источник правится вместе с телом:
// иначе «Regen from raw» вернул бы прежнюю роль, а подпись «origin above
// is ignored» врала бы о том, что в источнике лежит. Так же поступает
// Save choice вкладки Network (core.WriteTailscaleExitNodeChoice). Узел из
// ссылки или INI у Tailscale не бывает (URI-формы у схемы нет), но если
// происхождение всё же иного вида — оно не трогается, как у правки тела.
func writeTailscaleBody(node *wizardmodels.Node, ob map[string]interface{}) error {
	bodyBefore := node.Body
	scheme := tailscaleSchemeOfBody(ob)
	if scheme == "" {
		return fmt.Errorf("%s", locale.T("Node has no body to edit"))
	}
	res := nodeflow.Sanitize(scheme, ob)
	if res.Drop != nil {
		if msg := nodewarn.Summary(nodewarn.FromParsed([]nodeflow.Warning{*res.Drop})); msg != "" {
			return fmt.Errorf("%s", msg)
		}
		return fmt.Errorf("%s", res.Drop.Code)
	}
	if err := awgRejectedInput(res, ob, tailscaleRoleKeys); err != nil {
		return err
	}
	emitted, err := nodeflow.Emit(scheme, res.Clean)
	if err != nil {
		return err
	}
	// Emit снимает managed-ключ "type" — вернуть его обязан пишущий тело.
	stamped, err := config.StampBodyType(scheme, emitted, ob)
	if err != nil {
		return err
	}
	node.Body = stamped
	node.ReplaceDerivedWarnings(nodewarn.FromParsed(res.Warnings))
	// Вердикт ядра привязан к ТЕЛУ: смена роли сменила тело — приговор о
	// прежнем недействителен (SPEC 132, PARSING_PRINCIPLES §9.4).
	node.RevalidateCoreVerdictAfterBodyChange(bodyBefore)
	// Источник JSON-узла — тело, которое форма собрала: оно в форме
	// sing-box, вид `singbox` (у узла `xray` прежний текст Xray заменяется —
	// правка другим диалектом меняет вид, контракт 1.1.165 §11 п.4).
	// Запись без смены тела исходник не трогает: набранный текст с
	// комментариями иначе стал бы голым телом от повторного коммита формы.
	if (node.Origin == nil || node.Origin.IsJSON()) && !sameJSONValue(bodyBefore, stamped) {
		o := wizardmodels.Origin{}
		if node.Origin != nil {
			o = *node.Origin
		}
		o.Kind = wizardmodels.OriginKindSingbox
		o.Raw = string(stamped)
		node.Origin = &o
	}
	return nil
}

// tailscaleBlock — блок роли в tailnet в форме узла: виджеты плюс
// перечитывание из узла. Отдельный тип по той же причине, что и awgBlock:
// состояние блока живёт своей жизнью и перечитывается после Regen.
type tailscaleBlock struct {
	advExit  *widget.Check
	exitNode *widget.Entry
	// acceptRts — «Accept routes» под строкой Exit node; от роли выхода не зависит.
	acceptRts *widget.Check
	taildrop  *widget.Check
	// Настройки Taildrop записи узла (SPEC 179): действуют при разрешённом Taildrop.
	commands   *widget.Check
	autosave   *widget.Check
	doubleCopy *widget.Select
	// doubleCopyRow скрыт, когда жеста нет: удалённая машина, платформа без него.
	doubleCopyRow fyne.CanvasObject
	// doubleCopyChoices — устройства работающего узла; ok=false — жеста нет.
	doubleCopyChoices func() ([]corestate.TaildropPeer, bool)
	// doubleCopyPeers — подпись варианта выбора → устройство.
	doubleCopyPeers map[string]corestate.TaildropPeer
	// exitRow — строка, которую гасит галка «быть выходом».
	exitRow fyne.CanvasObject
	// content — всё, что блок добавляет в форму, одним объектом.
	content *fyne.Container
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
	b.advExit = widget.NewCheck(locale.T("Advertise this node as an exit node"), func(bool) {
		b.syncExitRole()
		commit()
	})

	b.acceptRts = widget.NewCheck(locale.T("Accept routes advertised by other nodes"), func(bool) { commit() })

	b.taildrop = widget.NewCheck(locale.T("Allow Taildrop (send and receive files)"), func(bool) {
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
	b.commands = widget.NewCheck(locale.T("Accept clipboard and links from my devices"), func(on bool) {
		recordEdit(func(n *wizardmodels.Node) { n.DisableTaildropCommands = !on })
	})
	b.autosave = widget.NewCheck(locale.T("Save received files to Downloads"), func(on bool) {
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
	b.doubleCopyRow = container.NewBorder(nil, nil, widget.NewLabel(locale.T("Send double copy to")), nil, b.doubleCopy)
	// Буфер, ссылки и Downloads — этого компьютера, узлу удалённой машины они ни к чему.
	if remoteTarget {
		b.commands.Hide()
		b.autosave.Hide()
	}

	note := widget.NewLabel(locale.T(tailscaleBlockNoteText))
	note.Wrapping = fyne.TextWrapWord
	note.Importance = widget.LowImportance

	b.exitRow = container.NewBorder(nil, nil, widget.NewLabel(locale.T("Exit node")), tailscaledoc.Button(tailscaledoc.UseExitNodeURL), b.exitNode)
	// Галка-переключатель роли стоит НАД тем, что от неё зависит: скрытая ею
	// строка лежит ниже, и переключение не двигает саму галку под курсором.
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
			if err := writeTailscaleBody(node, ob); err != nil {
				dialog.ShowError(err, win)
				return
			}
			if onApplied != nil {
				onApplied()
			}
		}, win)
	})
	b.content = container.NewVBox(
		sectionHeader(locale.T("Tailscale")),
		editAWG,
		tailscaledoc.With(b.advExit, tailscaledoc.AdvertiseExitURL),
		b.exitRow,
		tailscaledoc.With(b.acceptRts, tailscaledoc.SubnetRoutesURL),
		tailscaledoc.With(b.taildrop, tailscaledoc.TaildropURL),
		b.commands,
		b.autosave,
		b.doubleCopyRow,
		note,
	)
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
		b.doubleCopyRow.Hide()
		return
	}
	b.doubleCopyRow.Show()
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
	if b.advExit.Checked {
		b.exitRow.Hide()
		return
	}
	b.exitRow.Show()
}
