package business

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"singbox-launcher/core/config"
	corestate "singbox-launcher/core/state"
	"singbox-launcher/internal/locale"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// Непринятые строки ввода названы номером и причиной на языке окна; остальное
// добавлено.
func TestSkippedInputIsNamed(t *testing.T) {
	was := locale.GetLang()
	defer locale.SetLang(was)
	locale.LoadExternalLocales(filepath.Join("..", "..", "..", "bin", "locale"))
	locale.SetLang("ru")
	const good = "trojan://pw@t.example.com:443?sni=t.example.com#T"
	for name, tc := range map[string]struct {
		in, want string
		nodes    int
	}{
		"one broken link": {"vless://nothing", "ссылка vless не читается: в ссылке нет учётных данных (текста до @)", 0},
		"some of several": {good + "\nvless://nothing\n\n# note\nhello\nfoo://x@y:1", "Строка 2: ссылка vless не читается: в ссылке нет учётных данных (текста до @)\n" +
			"Строка 5: это не ссылка на сервер и не адрес подписки\nСтрока 6 (foo): такие ссылки не поддерживаются", 1},
		"a config after a link": {good + "\n[Interface]\nPrivateKey = x\n", "Строка 2: ", 1},
		"JSON":                  {`{"outbounds":[{"type":"trojan","tag":"A","server":"a.example.com","server_port":443,"password":"p"},{"type":"zzz","tag":"B"}]}`, `тип сервера "zzz" не поддерживается`, 1},
	} {
		parsed, err := parseSourceInput(tc.in, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := SkippedText(parsed.Skipped); !strings.HasPrefix(got, tc.want) || got == "" || len(parsed.Nodes) != tc.nodes {
			t.Errorf("%s: %d nodes, %q, want %q", name, len(parsed.Nodes), got, tc.want)
		}
	}

	var many []string
	for i := 0; i < 25; i++ {
		many = append(many, "line "+strconv.Itoa(i))
	}
	folder := corestate.NewFolderSource("F")
	folder.ID = "F"
	m := &wizardmodels.WizardModel{Sources: []corestate.Source{folder}}
	res, err := AppendNodesToFolder(m, "F", strings.Join(many, "\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(SkippedText(res.Skipped), "\n")
	if len(res.Skipped) != 25 || len(lines) != maxSkippedShown+1 || lines[maxSkippedShown] != "…и ещё 15" {
		t.Errorf("a long list: %q", lines)
	}

	if _, err := parseSourceInput(`{"type":`, 0); err == nil || !strings.HasPrefix(locale.ErrText(err), "это не JSON") {
		t.Errorf("broken JSON: %v", err)
	}
	if got := config.LocalReason(map[string]string{"reason": "rewrite.vless must be an object with the options of this server type"})["reason"]; got != "rewrite.vless должен быть объектом с настройками серверов этого типа" {
		t.Errorf("the reason of a chain: %q", got)
	}
}
