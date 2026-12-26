// File subscription_as_proxy.go — подписка, которая ни разу не загрузилась, а
// её адрес на деле HTTP(S)-прокси: признак для подсказки и замена записи
// сервером. Правило адреса — subscription.BareProxyLink, общее с L×Box.
package business

import (
	"errors"
	"fmt"
	"strings"

	"singbox-launcher/core/config"
	"singbox-launcher/core/config/subscription"
	corestate "singbox-launcher/core/state"
	wizardmodels "singbox-launcher/ui/configurator/models"
)

// FailedSubscriptionProxy — ссылка прокси для подписки src, у которой последняя
// загрузка не удалась, а удачных не было. ok == false — подсказывать нечего.
func FailedSubscriptionProxy(src *corestate.Source) (link string, ok bool) {
	if src == nil || src.UpdateStatus == nil || src.UpdateStatus.LastStatus != "err" {
		return "", false
	}
	return neverLoadedProxy(src)
}

func neverLoadedProxy(src *corestate.Source) (string, bool) {
	if src.Kind != corestate.SourceKindSubscription || len(src.Nodes) > 0 {
		return "", false
	}
	if st := src.UpdateStatus; st != nil && (st.LastSuccessAt != "" || st.LastStatus == "ok") {
		return "", false
	}
	return subscription.BareProxyLink(src.URL)
}

// ProxyCertCheckFailed — последняя загрузка упала на проверке сертификата.
func ProxyCertCheckFailed(src *corestate.Source) bool {
	return src != nil && src.UpdateStatus != nil && strings.Contains(src.UpdateStatus.LastErrorMsg, "x509:")
}

// ReplaceSubscriptionWithProxy ставит на место подписки id сервер HTTP(S)-прокси
// по тому же адресу. Имя, данное подписке, важнее имени после `#`.
// skipCertCheck — не проверять сертификат прокси. Ответ — ULID нового сервера;
// пусто без ошибки — заменять нечего: записи нет или она успела загрузиться.
func ReplaceSubscriptionWithProxy(m *wizardmodels.WizardModel, id string, skipCertCheck bool) (string, error) {
	if m == nil || strings.TrimSpace(id) == "" {
		return "", nil
	}
	at := -1
	for i := range m.Sources {
		if m.Sources[i].ID == id {
			at = i
			break
		}
	}
	if at < 0 {
		return "", nil
	}
	old := m.Sources[at]
	link, ok := neverLoadedProxy(&old)
	if !ok {
		return "", nil
	}
	tag := strings.TrimSpace(old.Name)
	if tag == "" {
		tag = extractURIFragment(link)
	}
	if tag == "" {
		tag = fmt.Sprintf("server-%d", len(m.Sources))
	}
	if skipCertCheck {
		base, name, named := strings.Cut(link, "#")
		sep := "?"
		if strings.Contains(base, "?") {
			sep = "&"
		}
		link = base + sep + "allowInsecure=1"
		if named {
			link += "#" + name
		}
	}
	mat, err := config.MaterializeServerNode(link, nil)
	if err != nil {
		return "", err
	}
	before := modelCopyForEdit(m)
	node := corestate.Node{
		Kind:     corestate.SourceKindServer,
		Enabled:  old.Enabled,
		Tag:      autoNamesForServer(m, -1, -1).Free(tag),
		Body:     mat.Body,
		Origin:   &corestate.Origin{Kind: mat.OriginKind, Raw: mat.OriginRaw},
		Warnings: mat.Warnings,
		Detour:   old.Detour,
	}
	m.Sources[at] = corestate.Source{Node: node, ID: corestate.MakeULID()}
	if refusal := relinkRefusal(before, m); refusal != "" {
		m.Sources = before.Sources
		return "", errors.New(refusal)
	}
	ClearContainerMemberLinks(m, id)
	return m.Sources[at].ID, nil
}
