// File source_body_edit.go — правка ТЕЛА узла-сервера из окна источника
// (SPEC 118 Т8).
//
// В модели v7 у server-узла одно тело (`body`) — готовый sing-box outbound, —
// и вкладка JSON правит именно его, а не «ручной config_json поверх URI»,
// как было до SPEC 118. Способов получить тело ровно два:
//
//   - Apply — пользователь вписал объект руками;
//   - Regen from raw — тело пересобирается из `origin.raw` (share-URI либо
//     исходный JSON), то есть из того, откуда узел изначально взялся.
//
// Оба идут через ЕДИНСТВЕННУЮ точку материализации (config.MaterializeServerNode)
// — ту же, что зовут fetch и миграция: вторая реализация разъехалась бы с
// первой на первой же правке эмиттера.
//
// Главное свойство обеих операций — ОТКАТ. Неразбираемый ввод оставляет узел
// ровно таким, каким он был: испортить рабочий узел неудачной попыткой его
// пересобрать нельзя. Поэтому обе функции ничего не мутируют до успеха и
// возвращают ошибку, а не пишут «пустое тело».
package tabs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	"singbox-launcher/internal/jsonfmt"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// classifyJSONEditInput — первая проверка текста Apply вкладки JSON, до
// ветвления на цепочку и сервер: документ ли это узла, массив ли тел, и
// разбирается ли он вообще.
//
// Комментарии `//`, `#`, `/* */` снимаются той же функцией, что у
// исходника узла (jsonfmt.StripComments, контракт 1.1.172): строгий разбор
// сырого текста отвергал на вкладке то, что лаунчер принимает везде, где
// читает JSON узла. Текст как набран вызывающий отдаёт дальше сам.
//
// Непустой `type` — требование ЦЕПОЧКИ (её объект — sing-box outbound). У
// сервера диалект решает реестр (контракт 1.1.165): Xray outbound несёт
// `protocol`, а не `type`, и проверка ключа здесь отвергала бы его до
// разбора (LxBox #209). У цепочки документов и массивов не бывает.
func classifyJSONEditInput(text string, isChain bool) (isDoc, isArray bool, err error) {
	parse := []byte(jsonfmt.StripComments(text))
	isDoc = !isChain && config.IsNodeDocument(parse)
	isArray = !isChain && !isDoc && config.IsNodeBodyArray(parse)
	if isDoc || isArray {
		return isDoc, isArray, nil
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(parse, &ob); err != nil {
		return false, false, errors.New(locale.Tf("Invalid JSON: %s", err.Error()))
	}
	if isChain {
		if t, _ := ob["type"].(string); strings.TrimSpace(t) == "" {
			return false, false, errors.New(locale.T("The outbound object must have a non-empty \"type\" field."))
		}
	}
	return false, false, nil
}

// authoredJSONWithComments — текст, который вкладка JSON показывает вместо
// тела: исходник узла, если он JSON и в нём есть комментарии (`//`, `#`,
// `/* */`, контракт 1.1.172).
//
// Тело комментариев не хранит, и вкладка, показывающая тело, после Apply и
// повторного открытия теряла закомментированную строку с экрана, хотя
// исходник её хранит (решение владельца 12.12: показывать текст как
// набран). Узел без комментариев и узел из ссылки или INI — как раньше,
// тело: там исходник и тело расходятся по форме, и показ исходника на
// вкладке «outbound» сбивал бы с толку.
func authoredJSONWithComments(node *wizardmodels.Node) (string, bool) {
	if node == nil || !node.Origin.IsJSON() {
		return "", false
	}
	raw := strings.TrimSpace(node.Origin.Raw)
	stripped := jsonfmt.StripComments(raw)
	if raw == "" || stripped == raw {
		return "", false
	}
	// Исходник показывается, только пока он описывает то же тело: правка
	// формой (обфускация AWG) меняет тело, не трогая исходник, и показ
	// прежнего текста выдал бы старые значения за текущие.
	var fromRaw, fromBody interface{}
	if json.Unmarshal([]byte(stripped), &fromRaw) != nil ||
		json.Unmarshal(node.Body, &fromBody) != nil ||
		!reflect.DeepEqual(fromRaw, fromBody) {
		return "", false
	}
	return raw, true
}

// sameJSONValue — одно ли значение у двух JSON-текстов (порядок ключей и
// пробелы не в счёт). Нужен записи формой: эмиттер может переставить ключи
// при тех же значениях, и такая запись — не правка узла.
func sameJSONValue(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	var va, vb interface{}
	if json.Unmarshal(a, &va) != nil || json.Unmarshal(b, &vb) != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

// applyServerBodyJSON — Apply вкладки JSON: текст → тело узла.
//
// json.Compact (а не Unmarshal→Marshal) сохраняет порядок ключей, который
// написал пользователь: пересортировка по алфавиту меняла бы тело на каждом
// сохранении и ломала байт-сравнение с эмиссией.
//
// Возвращает ошибку и НЕ трогает узел, если текст не JSON, не объект или без
// непустого `type` — ядро такой outbound не принимает, а принять его молча
// значило бы сломать весь конфиг ради одного узла.
//
// Аргумент — УЗЕЛ, а не Source: путь правки тела один на верхний узел
// (`&scratch.Node` в окне источника) и на узел контейнера (строка папки или
// подписки, W13 заход 2). Ни `Body`, ни `Origin` к Source-обвязке отношения
// не имеют — они поля `Node`, и сужение сигнатуры до них не даёт завести
// вторую реализацию «текст → тело» для узла папки (ловушка «эмиттер и парсер
// ходят парой»).
//
// ownContainer — узел свой: свободный сервер в корне или член папки, не узел
// подписки. Условие контейнера знает только вызывающий (адрес окна).
func applyServerBodyJSON(node *wizardmodels.Node, text string, ownContainer bool) error {
	if node == nil {
		return fmt.Errorf("no node")
	}
	// Ввод — JSON любого диалекта (контракт 1.1.165, PARSING_PRINCIPLES §11):
	// вид решает реестр, источник хранится в своём диалекте — голое тело как
	// набрано, документ обрезан до узловых массивов, у массива — первый
	// элемент. Об остатке сообщает вызывающий (jsonInputDropsRest).
	in, err := config.PrepareJSONSourceInput(text)
	if err != nil {
		return err
	}
	// Свой узел после ручной правки — источник заменяется введённым текстом
	// (§11 п.4: вставлен другой диалект — вид записи меняется), тело
	// sing-box-источника АВТОРСКОЕ (§10): реестр на нём сообщает, а не
	// правит; у Xray-источника тело — перевод, правила применяются как у
	// обычного тела. Предупреждение о потере ссылки показывает вызывающий
	// ДО вызова (ownEditDropsOrigin).
	//
	// Узел подписки — не свой: вид и исходник происхождения переживают правку
	// тела, и правила реестра применяются как у обычного тела.
	materialize := config.MaterializeServerNode
	if !ownContainer && node.Origin != nil && !node.Origin.IsJSON() {
		materialize = func(_ string, js json.RawMessage) (*config.ServerNodeMaterial, error) {
			return config.MaterializeEditedBody(js)
		}
	}
	mat, err := materialize("", json.RawMessage(in.Source))
	if err != nil {
		return err
	}
	bodyBefore := node.Body
	node.Body = mat.Body
	// Коды пересчитаны по НОВОМУ телу и замещают прежние целиком (Л5):
	// после правки тела старый набор описывает узел, которого больше нет.
	// Вердикт ядра — не код разбора, пересчётом он не снимается.
	node.ReplaceDerivedWarnings(mat.Warnings)
	// А вот СМЕНА ТЕЛА его снимает (SPEC 132, PARSING_PRINCIPLES §9.4): ядро судило о
	// прежнем теле, и к новому его приговор неприменим — узел включается
	// обратно и проверится следующей сборкой.
	node.RevalidateCoreVerdictAfterBodyChange(bodyBefore)

	// СВЯЗЬ С ПОДПИСКОЙ ручная правка рвёт (Д5, разыменование): тело
	// теперь наше, и следующий fetch не имеет права его переписать. Поэтому
	// origin.SubURL снимается — это ровно то, что делает
	// business.DereferenceNodeOrigin. Origin ПЕРЕСАЖИВАЕТСЯ на новый
	// экземпляр: Node несёт *Origin, и копии узла делят его с оригиналом.
	if node.Origin == nil || ownContainer {
		// Узел без происхождения собран прямо здесь из вставленного JSON, а
		// свой узел после правки происходит из неё: источник — введённый
		// текст своего диалекта.
		node.Origin = &wizardmodels.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw}
		return nil
	}
	// Узел подписки: ВИД и ИСХОДНИК происхождения переживают правку тела.
	// Узел, заведённый из wg-quick INI, иначе терял бы исходник (блок
	// [Interface]/[Peer] с комментариями), и «Regen from raw» пересобирал бы
	// его уже из нашего собственного вывода.
	if node.Origin.IsJSON() && (node.Origin.Raw != mat.OriginRaw || node.Origin.Kind != mat.OriginKind) {
		// Источник JSON-узла после правки — введённый текст в его диалекте:
		// Regen обязан пересобирать то тело, что видит пользователь.
		o := *node.Origin
		o.Kind = mat.OriginKind
		o.Raw = mat.OriginRaw
		node.Origin = &o
	}
	if node.Origin.SubURL != "" {
		o := *node.Origin
		o.SubURL = ""
		node.Origin = &o
	}
	return nil
}

// ownEditDropsOrigin — заменит ли правка JSON своего узла его исходник
// ссылку или INI (ownContainer: свободный сервер в корне или член папки).
// Вызывающий спрашивает подтверждение до applyServerBodyJSON: узел
// перестаёт быть связан со ссылкой, и реестр его больше не правит.
func ownEditDropsOrigin(node *wizardmodels.Node, ownContainer bool) bool {
	return ownContainer && node != nil && node.Origin != nil &&
		!node.Origin.IsJSON() && node.Origin.Raw != ""
}

// jsonInputDropsRest — осталось ли во вводе вкладки JSON что-то кроме
// сохранённого источника: ключи документа вне узловых массивов
// (`dns`/`route`/`routing`/…) или элементы массива после первого
// (PARSING_PRINCIPLES §11 п.2).
func jsonInputDropsRest(text string) bool {
	in, err := config.PrepareJSONSourceInput(text)
	return err == nil && in.RestDropped
}

// regenServerBodyFromRaw — «Regen from raw»: тело пересобирается из
// происхождения узла.
//
// Ветка выбирается по виду происхождения: JSON-узел разбирается как объект,
// всё остальное — как share-URI. Ошибка = ОТКАТ: узел остаётся прежним, и
// вызывающий показывает причину. Именно ради этого материализация идёт во
// временные переменные, а не прямо в поля источника.
func regenServerBodyFromRaw(node *wizardmodels.Node) error {
	if node == nil || node.Origin == nil {
		return fmt.Errorf("no origin to regenerate from")
	}
	return regenServerBodyFromRawText(node, node.Origin.Raw)
}

// regenServerBodyFromRawText — тот же Regen, но из ЯВНО переданного текста
// происхождения (SPEC 119, фаза 2).
//
// Нужен правке raw в окне узла: модель разрешает править исходник, но
// действует правка только через Regen (features/sources.md, §Происхождение).
// Пересборка идёт из текста, который пользователь видит в поле, а не из
// сохранённого в узле, — иначе кнопка Regen применяла бы прежний исходник и
// правка молча пропадала бы.
//
// Успех перезаписывает origin.raw новым текстом: он и есть новое
// происхождение узла. Ошибка — ОТКАТ, узел остаётся прежним.
func regenServerBodyFromRawText(node *wizardmodels.Node, raw string) error {
	if node == nil || node.Origin == nil {
		return fmt.Errorf("no origin to regenerate from")
	}
	if raw == "" {
		return fmt.Errorf("origin is empty")
	}
	// Правленый текст — новый вход (контракт 1.1.165, §11 п.1): вид
	// определяется по нему реестром, а не берётся из хранимого — иначе JSON,
	// вставленный в поле Origin ссылочного узла, разбирался бы как ссылка.
	// Документ и массив принимаются так же, как на вкладке JSON: документ
	// обрезается до узловых массивов, у массива берётся первый элемент.
	var (
		mat *config.ServerNodeMaterial
		err error
	)
	if subscription.IsJSONOriginText(raw) {
		var in *config.JSONSourceInput
		if in, err = config.PrepareJSONSourceInput(raw); err != nil {
			return err
		}
		mat, err = config.MaterializeServerNode("", json.RawMessage(in.Source))
	} else {
		mat, err = config.MaterializeServerNode(raw, nil)
	}
	if err != nil {
		return err
	}
	bodyBefore := node.Body
	node.Body = mat.Body
	// Regen пересобирает узел из исходника — значит и коды считаются заново
	// и замещают прежние (Л5, §3.5 «warnings замещаются, не дописываются»).
	// Вердикт ядра — не код разбора, пересчётом он не снимается; его снимает
	// СМЕНА ТЕЛА (SPEC 132, PARSING_PRINCIPLES §9.4).
	node.ReplaceDerivedWarnings(mat.Warnings)
	node.RevalidateCoreVerdictAfterBodyChange(bodyBefore)
	node.Origin = &wizardmodels.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw}
	return nil
}

// pendingEditChoice — ответ на вопрос о неприменённой правке редактора окна
// узла (вкладка JSON, поле Origin в режиме правки).
type pendingEditChoice int

const (
	// pendingEditApply — применить правку так же, как кнопкой Apply/Regen,
	// и продолжить начатое действие.
	pendingEditApply pendingEditChoice = iota
	// pendingEditDiscard — вернуть редактор к применённому значению и
	// продолжить начатое действие.
	pendingEditDiscard
	// pendingEditCancel — остаться в редакторе: начатое действие отменяется.
	pendingEditCancel
)

// editPending — отличается ли текст редактора от последнего применённого.
// Пробелы по краям правкой не считаются: редактор может их добавить сам, и
// вопрос без правки был бы ложным.
func editPending(current, applied string) bool {
	return strings.TrimSpace(current) != strings.TrimSpace(applied)
}

// pendingEditGuard — неприменённая правка одного редактора окна узла.
//
// Окно правит рабочую копию, а текст редактора становится частью копии
// только по Apply. Save, Cancel, закрытие окна и уход с вкладки, где форма
// перерисует редактор, иначе молча выбрасывали набранное. Guard ставит
// вопрос перед любым из этих действий.
type pendingEditGuard struct {
	// pending — есть ли сейчас неприменённая правка.
	pending func() bool
	// ask показывает вопрос и отдаёт ответ в callback.
	ask func(answer func(pendingEditChoice))
	// apply применяет правку; onApplied зовётся только при успехе. Ошибку
	// apply показывает сам и onApplied не зовёт: действие не продолжается,
	// набранный текст остаётся в редакторе.
	apply func(onApplied func())
	// discard возвращает редактор к применённому значению.
	discard func()
}

// run выполняет proceed, если правки нет; иначе — после ответа на вопрос.
// onCancel (может быть nil) зовётся, когда человек выбрал остаться.
func (g pendingEditGuard) run(proceed, onCancel func()) {
	if g.pending == nil || !g.pending() {
		proceed()
		return
	}
	g.ask(func(c pendingEditChoice) {
		switch c {
		case pendingEditApply:
			g.apply(proceed)
		case pendingEditDiscard:
			g.discard()
			proceed()
		default:
			if onCancel != nil {
				onCancel()
			}
		}
	})
}

// runPendingEditGuards проверяет guards по очереди: каждый следующий — после
// того, как предыдущий пропустил действие.
func runPendingEditGuards(guards []pendingEditGuard, proceed, onCancel func()) {
	if len(guards) == 0 {
		proceed()
		return
	}
	guards[0].run(func() { runPendingEditGuards(guards[1:], proceed, onCancel) }, onCancel)
}
