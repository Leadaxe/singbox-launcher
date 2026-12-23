package configurator

// Ссылка lxbox:// открыта снаружи (SPEC 220): Конфигуратор этого компьютера и
// окно с тем, что она несёт. Без подтверждения ничего не добавляется.

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"

	"singbox-launcher/core"
	"singbox-launcher/core/lxboxlink"
	wizardtemplate "singbox-launcher/core/template"
	"singbox-launcher/core/uiservice"
	"singbox-launcher/internal/dialogs"
	"singbox-launcher/internal/locale"
	wizardpresentation "singbox-launcher/ui/configurator/presentation"
	wizardtabs "singbox-launcher/ui/configurator/tabs"
)

// pendingLinks — ссылки, которые ждут окна: шаблон ещё скачивается или не
// скачался. Их покажет Конфигуратор, когда откроется. Только UI-поток.
var pendingLinks []string

// OpenLink открывает ссылку lxbox://. Негодная — ошибка в окне parent,
// Конфигуратор ради неё не открывается. Уже открытый Конфигуратор только
// поднимается: несохранённые правки в нём остаются. Только UI-поток.
func OpenLink(parent fyne.Window, link string) {
	if action, _, ok := lxboxlink.Split(link); !ok || action != lxboxlink.ActionRules {
		if _, err := lxboxlink.Parse(link); err != nil {
			// Поверх того окна, которое сейчас впереди.
			if e, ok := localWizard(); ok {
				parent = e.Window
			}
			dialogs.ShowInfo(parent, locale.T("lxbox:// link"), wizardtabs.LinkErrorText(err))
			return
		}
	}
	pendingLinks = append(pendingLinks, link)
	ShowConfigWizard(parent)
	openPendingLinks()
}

// openPendingLinks показывает ждущие ссылки, если Конфигуратор этого
// компьютера открыт; иначе они ждут дальше.
func openPendingLinks() {
	e, ok := localWizard()
	if len(pendingLinks) == 0 || !ok || e.OpenLink == nil {
		return
	}
	links := pendingLinks
	pendingLinks = nil
	for _, l := range links {
		e.OpenLink(l)
	}
}

// localWizard — открытый Конфигуратор этого компьютера.
func localWizard() (uiservice.WizardWindowEntry, bool) {
	ac := core.GetController()
	if ac == nil || ac.UIService == nil {
		return uiservice.WizardWindowEntry{}, false
	}
	return ac.UIService.WizardWindowFor(wizardtemplate.LocalTarget().WizardWindowKey())
}

// openLinkInWizard выбирает вкладку источников и показывает окно подтверждения.
func openLinkInWizard(presenter *wizardpresentation.WizardPresenter, guiState *wizardpresentation.GUIState, link string) {
	if action, _, _ := lxboxlink.Split(link); action != lxboxlink.ActionRules {
		selectTab(guiState.Tabs, locale.T("Sources"))
	}
	wizardtabs.OpenLink(presenter, guiState, link)
}

func selectTab(tabs *container.AppTabs, title string) {
	if tabs == nil {
		return
	}
	for _, it := range tabs.Items {
		if it.Text == title {
			tabs.Select(it)
			return
		}
	}
}
