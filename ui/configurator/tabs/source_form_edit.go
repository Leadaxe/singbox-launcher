// File source_form_edit.go — правка готового узла формой схемы в окне узла
// (SPEC 167 §2.3, для любой схемы с формой реестра — SPEC 168 §2.2).
//
// Те же поля и блоки, что у конструктора «Add server»: оба собирают
// wizarddialogs.NodeForm на общей модели wizardbusiness.NodeFormModel
// (раскладка по reg.FormFields схемы). Имени здесь нет — тег узла правится
// своим полем окна.
//
// Форма пишет только свои пути поверх ТЕКУЩЕГО тела узла: cookie, token,
// сертификаты клиента, detour, второй пир WireGuard и прочие ключи из JSON
// остаются как есть. Скрытое visible_when поле из тела не снимается.
// Обфускацию AmneziaWG (блок `amnezia` схемы wireguard) форма здесь не
// рисует: её правит source_awg_edit.go — один редактор на поле (снятие при
// detour, перечитывание после пересборки).
//
// Правка пишется в узел рабочей копии сразу, как у блоков AWG и Tailscale
// (до Save окна узел живёт в scratch). Негодный набор в тело не едет и не
// ругается модалкой на каждый символ: причина видна строкой под блоком.
package tabs

import (
	"encoding/json"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"singbox-launcher/core/config/configtypes"
	"singbox-launcher/core/config/registry"
	"singbox-launcher/core/stateedit"
	"singbox-launcher/internal/fynewidget"
	"singbox-launcher/internal/locale"
	wizardbusiness "singbox-launcher/ui/configurator/business"
	wizarddialogs "singbox-launcher/ui/configurator/dialogs"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// nodeFormEditSkipBlocks — блоки формы, которые в окне узла правит другой
// редактор: обфускация AmneziaWG — блок source_awg_edit.go.
var nodeFormEditSkipBlocks = []string{"amnezia"}

// nodeFormWarpSkipPaths — адрес, порт, версия HTTP и имя сайта сервера WARP: их правят
// строки Server, Port, HTTP version и SNI (source_warp_server.go).
var nodeFormWarpSkipPaths = []string{"server", "server_port", "peers.0.address", "peers.0.port", "vhttp", "tls.server_name"}

// nodeFormBodyOf — схема и тело узла картой, если у схемы узла (по типу
// тела через реестр) есть форма; "" — нет.
func nodeFormBodyOf(node *wizardmodels.Node) (string, map[string]interface{}) {
	if node == nil || len(node.Body) == 0 {
		return "", nil
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(node.Body, &ob); err != nil {
		return "", nil
	}
	t, _ := ob["type"].(string)
	reg, err := registry.Get()
	if err != nil {
		return "", nil
	}
	scheme, ok := reg.NodeSchemeForSingboxType(t)
	if !ok || reg.Form(scheme) == nil || wizardbusiness.NodeFormSchemeLabel(scheme) == "" {
		return "", nil
	}
	return scheme, ob
}

// nodeFormEditableNode — схема узла, если блок правки показывать узлу
// (проверка по ТЕЛУ: узел мог приехать из конструктора, JSON или бэкапа);
// "" — не показывать.
func nodeFormEditableNode(node *wizardmodels.Node) string {
	scheme, _ := nodeFormBodyOf(node)
	return scheme
}

// writeNodeFormBody — запись тела формой (stateedit.WriteBody — та же, что у блоков
// AWG и Tailscale и у Debug API). Отказ — откат, текст на языке окна.
func writeNodeFormBody(node *wizardmodels.Node, scheme string, ob map[string]interface{}) error {
	return wizardbusiness.BodyRefusalText(stateedit.WriteBody(node, scheme, ob, nil), nil)
}

// sourceAfterFormWrite — исходник после записи тела любой формой окна узла
// (схема, обфускация, Tailscale; решение владельца 12.12: любая правка узла —
// новый источник, «всегда полная замена»). settled — тело, которое окно видело до
// записи. true — узел отвязан от подписки, вызывающий сообщает об этом один раз.
func sourceAfterFormWrite(node *wizardmodels.Node, settled json.RawMessage, own bool) bool {
	return stateedit.SourceAfterWrite(node, settled, own)
}

// nodeFormBlock — блок правки узла формой его схемы.
type nodeFormBlock struct {
	scheme string
	form   *wizarddialogs.NodeForm
	title  *fynewidget.Label
	// status — причина, по которой набранное не записано (пусто — записано).
	status  *widget.Label
	content *fyne.Container
	syncing bool
}

// newNodeFormBlock собирает блок для схемы scheme. nil — у реестра нет
// формы схемы.
//
// nodeRef отдаёт узел рабочей копии, onApplied зовётся после успешной
// записи в тело (перерисовка JSON, пометка изменений). warp — узел WARP: адреса,
// порта, версии HTTP и имени сайта в форме нет.
func newNodeFormBlock(
	scheme string,
	warp bool,
	nodeRef func() *wizardmodels.Node,
	onApplied func(),
) *nodeFormBlock {
	b := &nodeFormBlock{scheme: scheme}
	b.status = widget.NewLabel("")
	b.status.Wrapping = fyne.TextWrapWord
	b.status.Importance = widget.WarningImportance
	b.status.Hide()

	commit := func() {
		if b.syncing || b.form == nil {
			return
		}
		node := nodeRef()
		if node == nil {
			return
		}
		// Основа — ТЕКУЩЕЕ тело узла: его мог переписать другой редактор
		// окна (обфускация AWG, вкладка JSON) после загрузки формы.
		if s, ob := nodeFormBodyOf(node); s == b.scheme && ob != nil {
			b.form.SetBase(ob)
		}
		body, err := b.form.Body()
		if err == nil {
			err = b.form.Verdict(body)
		}
		if err == nil {
			err = writeNodeFormBody(node, b.scheme, body)
		}
		if err != nil {
			b.setStatus(err.Error())
			return
		}
		b.setStatus("")
		// Записанное тело — новая основа формы. Виджеты не перезаписываются —
		// человек ещё печатает.
		if _, ob := nodeFormBodyOf(node); ob != nil {
			b.form.SetBase(ob)
			b.title.SetText(nodeFormTitle(scheme, ob))
		}
		if onApplied != nil {
			onApplied()
		}
	}
	opts := wizardbusiness.NodeFormOptions{SkipBlocks: nodeFormEditSkipBlocks}
	if warp {
		opts.SkipPaths = nodeFormWarpSkipPaths
	}
	form, err := wizarddialogs.NewNodeForm(scheme, opts, commit)
	if err != nil {
		return nil
	}
	b.form = form
	_, ob := nodeFormBodyOf(nodeRef())
	b.title = sectionHeader(nodeFormTitle(scheme, ob))
	b.content = fynewidget.NewCards(
		b.title,
		form.Object(),
		b.status,
	)
	return b
}

// setScroll — прокрутка вкладки, в которой стоит блок (NodeForm.SetScroll).
func (b *nodeFormBlock) setScroll(s *container.Scroll) {
	if b != nil && b.form != nil {
		b.form.SetScroll(s)
	}
}

func (b *nodeFormBlock) setStatus(text string) {
	b.status.SetText(text)
	if text == "" {
		b.status.Hide()
		return
	}
	b.status.Show()
}

// load перечитывает форму из узла: открытие окна, Regen происхождения,
// правка вкладки JSON.
func (b *nodeFormBlock) load(node *wizardmodels.Node) {
	if b == nil || b.form == nil {
		return
	}
	s, ob := nodeFormBodyOf(node)
	if s != b.scheme {
		ob = nil // тело сменило схему — блок этой схемы окно не покажет
	}
	b.syncing = true
	b.form.Load(ob)
	b.title.SetText(nodeFormTitle(b.scheme, ob))
	b.syncing = false
	b.setStatus("")
}

// nodeFormTitle — заголовок формы: имя схемы, у HTTP-прокси по TLS — «HTTPS».
func nodeFormTitle(scheme string, body map[string]interface{}) string {
	if scheme == "http" {
		return configtypes.BodyProtocolDisplay(scheme, body)
	}
	return locale.T(wizardbusiness.NodeFormSchemeLabel(scheme))
}
