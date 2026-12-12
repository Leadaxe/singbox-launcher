// File source_body_edit_test.go — правка тела server-узла из окна источника
// (SPEC 118 Т8, поведенческие проверки W6).
//
// Единственное, чего нельзя допустить у обеих кнопок вкладки JSON, — испортить
// рабочий узел неудачной попыткой: ошибка обязана быть ОТКАТОМ, а не
// полупринятой правкой. До SPEC 118 «Reset to URI» переписывал ConfigJSON
// пустотой, и узел с неразбираемым URI терял тело, которое до этого работало.
package tabs

import (
	"encoding/json"
	"strings"
	"testing"

	wizardmodels "singbox-launcher/ui/configurator/models"
)

const workingBody = `{"type":"trojan","server":"a.example","server_port":443,"password":"p"}`

func serverWithBody(originKind, originRaw string) *wizardmodels.Source {
	return &wizardmodels.Source{Node: wizardmodels.Node{
		Kind:    wizardmodels.SourceKindServer,
		Tag:     "srv",
		Enabled: true,
		Body:    json.RawMessage(workingBody),
		Origin:  &wizardmodels.Origin{Kind: originKind, Raw: originRaw},
	}}
}

// Regen на неразбираемом raw — откат: тело и происхождение те же.
func TestRegenFromRawRollsBackOnBrokenRaw(t *testing.T) {
	src := serverWithBody(wizardmodels.OriginKindURI, "vless://not-a-valid-uri")

	if err := regenServerBodyFromRaw(&src.Node); err == nil {
		t.Fatal("неразбираемый raw принят без ошибки — узел молча испорчен")
	}
	if string(src.Body) != workingBody {
		t.Errorf("тело изменилось при откате: %s", src.Body)
	}
	if src.Origin == nil || src.Origin.Raw != "vless://not-a-valid-uri" {
		t.Errorf("происхождение изменилось при откате: %+v", src.Origin)
	}
}

// Regen на рабочем URI пересобирает тело — и делает это ТЕМ ЖЕ путём, что
// fetch и миграция: тело валидный sing-box outbound с типом.
func TestRegenFromRawRebuildsBody(t *testing.T) {
	const uri = "vless://b831381d-6324-4d53-ad4f-8cda48b30811@nl.example:443?security=tls&sni=nl.example#nl"
	src := serverWithBody(wizardmodels.OriginKindURI, uri)

	if err := regenServerBodyFromRaw(&src.Node); err != nil {
		t.Fatalf("рабочий URI не пересобрался: %v", err)
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(src.Body, &ob); err != nil {
		t.Fatalf("тело после Regen не JSON: %v", err)
	}
	if ob["type"] != "vless" {
		t.Errorf("тип тела = %v, ожидали vless", ob["type"])
	}
	if ob["server"] != "nl.example" {
		t.Errorf("сервер = %v, ожидали nl.example", ob["server"])
	}
	// Тег и detour — собственность модели: в теле их быть не должно, иначе
	// сборка проштамповала бы их поверх и получила два источника правды.
	if _, has := ob["detour"]; has {
		t.Error("тело несёт detour — он собственность модели, не тела")
	}
	// Происхождение остаётся URI: Regen не переписывает то, ИЗ ЧЕГО узел.
	if src.Origin == nil || src.Origin.Raw != uri {
		t.Errorf("Regen переписал происхождение: %+v", src.Origin)
	}
}

// Regen без происхождения — ошибка, а не пустое тело.
func TestRegenFromRawWithoutOrigin(t *testing.T) {
	src := &wizardmodels.Source{Node: wizardmodels.Node{
		Kind: wizardmodels.SourceKindServer, Body: json.RawMessage(workingBody)}}
	if err := regenServerBodyFromRaw(&src.Node); err == nil {
		t.Fatal("узел без origin пересобрался из ниоткуда")
	}
	if string(src.Body) != workingBody {
		t.Errorf("тело изменилось: %s", src.Body)
	}
}

// Apply на битом вводе — откат; на валидном — тело принято, а происхождение
// становится JSON-овым (узел собран руками, а не из URI).
func TestApplyServerBodyJSON(t *testing.T) {
	t.Run("битый JSON откатывается", func(t *testing.T) {
		src := serverWithBody(wizardmodels.OriginKindURI, "vless://x")
		if err := applyServerBodyJSON(&src.Node, "{not json", true); err == nil {
			t.Fatal("битый JSON принят")
		}
		if string(src.Body) != workingBody {
			t.Errorf("тело изменилось при откате: %s", src.Body)
		}
	})

	t.Run("объект без type откатывается", func(t *testing.T) {
		src := serverWithBody(wizardmodels.OriginKindURI, "vless://x")
		if err := applyServerBodyJSON(&src.Node, `{"server":"a.example"}`, true); err == nil {
			t.Fatal("outbound без type принят — ядро на нём не стартует")
		}
		if string(src.Body) != workingBody {
			t.Errorf("тело изменилось при откате: %s", src.Body)
		}
	})

	t.Run("узел подписки: объект принят, порядок ключей и происхождение сохранены", func(t *testing.T) {
		src := serverWithBody(wizardmodels.OriginKindURI, "vless://x")
		const edited = `{"type":"trojan","server":"b.example","server_port":8443,"password":"q"}`
		if err := applyServerBodyJSON(&src.Node, edited, false); err != nil {
			t.Fatalf("валидный объект отвергнут: %v", err)
		}
		// Порядок ключей — это то, что написал пользователь: пересортировка
		// меняла бы тело на каждом сохранении.
		if !strings.HasPrefix(string(src.Body), `{"type":"trojan","server":"b.example"`) {
			t.Errorf("порядок ключей не сохранён: %s", src.Body)
		}
		// Происхождение ПЕРЕЖИВАЕТ правку тела: правка тела — это правка
		// тела, а не смена того, откуда узел взялся. Иначе узел из wg-quick
		// INI после первой же правки JSON терял исходник со всеми
		// комментариями, и «Regen from raw» пересобирал его уже из нашего
		// собственного вывода.
		if src.Origin == nil || src.Origin.Kind != wizardmodels.OriginKindURI {
			t.Errorf("происхождение = %+v, ожидали прежний uri — правка тела его не меняет", src.Origin)
		}
		if src.Origin != nil && src.Origin.Raw != "vless://x" {
			t.Errorf("исходник переписан: %q", src.Origin.Raw)
		}
	})

	// Свой узел (сервер в корне, член папки) из ссылки или INI после правки
	// JSON: источник — голое тело, вид json, тело авторское (контракт 1.1.88,
	// LxBox §576).
	for _, kind := range []string{wizardmodels.OriginKindURI, wizardmodels.OriginKindWGIni} {
		t.Run("свой узел из "+kind+": источник становится голым телом", func(t *testing.T) {
			src := serverWithBody(kind, "raw-source")
			if !ownEditDropsOrigin(&src.Node, true) {
				t.Fatal("подтверждение о потере источника не запрошено")
			}
			if ownEditDropsOrigin(&src.Node, false) {
				t.Fatal("у узла подписки источник не меняется — подтверждение лишнее")
			}
			const edited = `{"type":"trojan","server":"b.example","server_port":8443,"password":"q","foo":1}`
			if err := applyServerBodyJSON(&src.Node, edited, true); err != nil {
				t.Fatalf("правка отвергнута: %v", err)
			}
			if src.Origin == nil || src.Origin.Kind != wizardmodels.OriginKindSingbox || src.Origin.Raw != edited {
				t.Fatalf("источник = %+v, ожидали json с голым телом", src.Origin)
			}
			if !src.Node.Authored() {
				t.Error("тело своего узла после правки JSON не авторское")
			}
			// Мягкое правило (лишний ключ) тело не правит: код с applied:false.
			if !strings.Contains(string(src.Body), `"foo"`) {
				t.Errorf("реестр правит авторское тело: %s", src.Body)
			}
		})
	}

	t.Run("массив тел: в источник первый элемент, остаток назван", func(t *testing.T) {
		src := serverWithBody(wizardmodels.OriginKindSingbox, workingBody)
		const arr = `[{"type":"trojan","server":"b.example","server_port":8443,"password":"q"},{"type":"trojan","server":"c.example","server_port":443,"password":"r"}]`
		if !jsonInputDropsRest(arr) {
			t.Error("остаток массива не назван")
		}
		if err := applyServerBodyJSON(&src.Node, arr, true); err != nil {
			t.Fatalf("массив отвергнут: %v", err)
		}
		const first = `{"type":"trojan","server":"b.example","server_port":8443,"password":"q"}`
		if src.Origin == nil || src.Origin.Raw != first {
			t.Fatalf("источник = %+v, ожидали первый элемент", src.Origin)
		}
		if jsonInputDropsRest(`[` + first + `]`) {
			t.Error("массив из одного тела объявлен с остатком")
		}
		if err := applyServerBodyJSON(&src.Node, `[]`, true); err == nil {
			t.Error("пустой массив принят")
		}
	})

	t.Run("документ с несколькими узлами: источник — документ целиком, тело — первый узел", func(t *testing.T) {
		src := serverWithBody(wizardmodels.OriginKindSingbox, workingBody)
		const doc = `{"outbounds":[{"type":"direct","tag":"direct"},{"type":"selector","tag":"sel","outbounds":["x"]},` +
			`{"type":"trojan","server":"b.example","server_port":8443,"password":"q"},` +
			`{"type":"trojan","server":"c.example","server_port":443,"password":"r"}]}`
		// Контракт 1.1.165 §11 п.2: узловые массивы хранятся целиком, остаток
		// — только ключи вне них; здесь их нет.
		if jsonInputDropsRest(doc) {
			t.Error("документ из одних узлов объявлен с остатком")
		}
		if err := applyServerBodyJSON(&src.Node, doc, true); err != nil {
			t.Fatalf("документ отвергнут: %v", err)
		}
		if src.Origin == nil || src.Origin.Kind != wizardmodels.OriginKindSingbox || src.Origin.Raw != doc {
			t.Fatalf("источник = %+v, ожидали документ целиком", src.Origin)
		}
		if !strings.Contains(string(src.Body), `"b.example"`) {
			t.Errorf("тело = %s, ожидали первый узел документа", src.Body)
		}
		const withRoute = `{"outbounds":[{"type":"trojan","server":"b.example","server_port":8443,"password":"q"}],"route":{"final":"x"}}`
		if !jsonInputDropsRest(withRoute) {
			t.Error("остаток документа (route) не назван")
		}
		if err := applyServerBodyJSON(&src.Node, withRoute, true); err != nil {
			t.Fatalf("документ с route отвергнут: %v", err)
		}
		const trimmed = `{"outbounds":[{"type":"trojan","server":"b.example","server_port":8443,"password":"q"}]}`
		if src.Origin == nil || src.Origin.Raw != trimmed {
			t.Fatalf("источник = %+v, ожидали документ без route", src.Origin)
		}
	})

	t.Run("Xray outbound в своём узле: вид меняется на xray, тело не авторское", func(t *testing.T) {
		src := serverWithBody(wizardmodels.OriginKindSingbox, workingBody)
		const xr = `{"tag":"xr","protocol":"vless","settings":{"vnext":[{"address":"b.example","port":443,` +
			`"users":[{"id":"11111111-2222-3333-4444-555555555555"}]}]},"streamSettings":{"network":"tcp","security":"none"}}`
		if err := applyServerBodyJSON(&src.Node, xr, true); err != nil {
			t.Fatalf("Xray outbound отвергнут: %v", err)
		}
		if src.Origin == nil || src.Origin.Kind != wizardmodels.OriginKindXray || src.Origin.Raw != xr {
			t.Fatalf("источник = %+v, ожидали xray с текстом как набран", src.Origin)
		}
		if src.Node.Authored() {
			t.Error("тело узла из Xray объявлено авторским")
		}
		if !strings.Contains(string(src.Body), `"vless"`) || !strings.Contains(string(src.Body), `"b.example"`) {
			t.Errorf("тело = %s, ожидали перевод vless", src.Body)
		}
	})

	t.Run("документ из служебных и групп откатывается", func(t *testing.T) {
		src := serverWithBody(wizardmodels.OriginKindSingbox, workingBody)
		const doc = `{"outbounds":[{"type":"direct","tag":"direct"},{"type":"block","tag":"block"},{"type":"urltest","tag":"u","outbounds":["direct"]}]}`
		if err := applyServerBodyJSON(&src.Node, doc, true); err == nil {
			t.Fatal("документ без узла принят")
		}
		if string(src.Body) != workingBody {
			t.Errorf("тело изменилось при откате: %s", src.Body)
		}
	})
}

// Save окна узла с неприменённой правкой JSON: вопрос задаётся, «Discard
// changes» сохраняет прежнее тело, «Apply and save» — новое, неверный JSON
// не сохраняет ничего. Путь данных настоящий: рабочая копия окна →
// applyServerBodyJSON (Apply) → mergeEditedSourceIntoModel (Save).
func TestUnappliedJSONAskedBeforeSave(t *testing.T) {
	const edited = `{"type":"trojan","server":"a.example","server_port":8443,"password":"p"}`

	type outcome struct {
		asked, saved bool
		port         float64
	}
	run := func(editorText string, choice pendingEditChoice) outcome {
		m := &wizardmodels.WizardModel{Sources: []wizardmodels.Source{*serverWithBody(wizardmodels.OriginKindSingbox, workingBody)}}
		scratch := cloneSource(&m.Sources[0])
		applied := workingBody // последний текст, показанный редактором
		var o outcome
		g := pendingEditGuard{
			pending: func() bool { return editPending(editorText, applied) },
			ask: func(answer func(pendingEditChoice)) {
				o.asked = true
				answer(choice)
			},
			apply: func(onApplied func()) {
				if err := applyServerBodyJSON(&scratch.Node, editorText, true); err != nil {
					return // ошибку показывает окно; Save не продолжается
				}
				applied = editorText
				onApplied()
			},
			discard: func() { editorText = applied },
		}
		runPendingEditGuards([]pendingEditGuard{g}, func() {
			o.saved = true
			mergeEditedSourceIntoModel(m, 0, &scratch, nil)
		}, nil)
		var ob map[string]interface{}
		if err := json.Unmarshal(m.Sources[0].Body, &ob); err != nil {
			t.Fatalf("тело в модели не JSON: %v", err)
		}
		o.port, _ = ob["server_port"].(float64)
		return o
	}

	if o := run(workingBody+"\n", pendingEditApply); o.asked || !o.saved || o.port != 443 {
		t.Errorf("без правки: %+v, ожидали Save без вопроса", o)
	}
	if o := run(edited, pendingEditDiscard); !o.asked || !o.saved || o.port != 443 {
		t.Errorf("Discard: %+v, ожидали вопрос, Save и прежний порт 443", o)
	}
	if o := run(edited, pendingEditApply); !o.asked || !o.saved || o.port != 8443 {
		t.Errorf("Apply and save: %+v, ожидали вопрос, Save и новый порт 8443", o)
	}
	if o := run(edited, pendingEditCancel); !o.asked || o.saved {
		t.Errorf("Cancel: %+v, ожидали вопрос и без Save", o)
	}
	if o := run(`{"type":"trojan",`, pendingEditApply); !o.asked || o.saved || o.port != 443 {
		t.Errorf("неверный JSON: %+v, ожидали вопрос, без Save, порт 443", o)
	}
}

// Apply вкладки JSON с закомментированными строками (`#`, `//`, `/* */`):
// принимается так же, как исходник узла в остальном лаунчере (контракт
// 1.1.172). Закомментированное в тело не попадает, а исходник своего узла
// хранит текст как набран — с комментариями.
func TestApplyJSONAcceptsComments(t *testing.T) {
	const text = `{
  "type": "trojan",
  # "server": "old.example",
  "server": "a.example", // основной
  /* "server_port": 8443, */
  "server_port": 443,
  "password": "p#1//x"
}`
	isDoc, isArray, err := classifyJSONEditInput(text, false)
	if err != nil {
		t.Fatalf("текст с комментариями отвергнут: %v", err)
	}
	if isDoc || isArray {
		t.Fatalf("голое тело распознано как документ/массив: doc=%v array=%v", isDoc, isArray)
	}
	src := serverWithBody(wizardmodels.OriginKindSingbox, workingBody)
	if err := applyServerBodyJSON(&src.Node, text, true); err != nil {
		t.Fatalf("Apply с комментариями: %v", err)
	}
	var ob map[string]interface{}
	if err := json.Unmarshal(src.Body, &ob); err != nil {
		t.Fatalf("тело после Apply не JSON: %v", err)
	}
	if ob["server"] != "a.example" || ob["server_port"] != float64(443) || ob["password"] != "p#1//x" {
		t.Errorf("тело взяло закомментированное или испортило строку: %s", src.Body)
	}
	if src.Origin == nil || src.Origin.Raw != text {
		t.Errorf("исходник не сохранил текст как набран: %+v", src.Origin)
	}

	// Цепочка: тот же разбор, комментарий не ломает проверку `type`.
	if _, _, err := classifyJSONEditInput("{\n # x\n \"type\": \"selector\" // y\n}", true); err != nil {
		t.Errorf("цепочка с комментариями отвергнута: %v", err)
	}
}

// После Apply с комментариями вкладка JSON показывает текст как набран
// (решение владельца 12.12): закомментированная строка не пропадает с
// экрана. Узел без комментариев и узел из ссылки — тело, как раньше.
func TestJSONTabShowsAuthoredTextWithComments(t *testing.T) {
	const text = "{\n  \"type\": \"trojan\",\n  // \"server\": \"old.example\",\n  \"server\": \"a.example\",\n  \"server_port\": 443,\n  \"password\": \"p\"\n}"
	src := serverWithBody(wizardmodels.OriginKindSingbox, workingBody)
	if err := applyServerBodyJSON(&src.Node, text, true); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got, ok := authoredJSONWithComments(&src.Node); !ok || got != text {
		t.Errorf("вкладка не покажет текст с комментарием: ok=%v %q", ok, got)
	}
	plain := serverWithBody(wizardmodels.OriginKindSingbox, workingBody)
	if _, ok := authoredJSONWithComments(&plain.Node); ok {
		t.Error("узел без комментариев показан исходником, а не телом")
	}
	link := serverWithBody(wizardmodels.OriginKindURI, "trojan://p@a.example:443#x // y")
	if _, ok := authoredJSONWithComments(&link.Node); ok {
		t.Error("узел из ссылки показан исходником")
	}
}

// Узел AWG (WireGuard с обфускацией) с закомментированным адресом: тело
// совпадает с текстом без комментариев — вкладка показывает текст; после
// правки тела в обход исходника (форма обфускации) — тело.
func TestJSONTabAuthoredAWGAndStaleSource(t *testing.T) {
	const text = `{
  "type": "wireguard",
  "address": [
    // "172.16.0.2/32",
    "2606:4700:110:8c68:cd26:dea:77b:8db3/128"
  ],
  "h1": 1, "h2": 2, "h3": 3, "h4": 4,
  "jc": 6, "jmax": 50, "jmin": 10,
  "mtu": 1280,
  "private_key": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
  "peers": [{"address": "8.34.70.9", "port": 8886,
    "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
    "allowed_ips": ["0.0.0.0/0", "::/0"]}]
}`
	src := serverWithBody(wizardmodels.OriginKindSingbox, workingBody)
	if err := applyServerBodyJSON(&src.Node, text, true); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if strings.Contains(string(src.Body), "172.16.0.2") {
		t.Errorf("закомментированный адрес попал в тело: %s", src.Body)
	}
	if got, ok := authoredJSONWithComments(&src.Node); !ok || got != text {
		t.Fatalf("вкладка не покажет текст с комментарием, тело: %s", src.Body)
	}
	src.Body = json.RawMessage(strings.Replace(string(src.Body), `"jc":6`, `"jc":7`, 1))
	if _, ok := authoredJSONWithComments(&src.Node); ok {
		t.Error("после правки тела в обход исходника показан прежний текст")
	}
}
